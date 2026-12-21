package schemavalidator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

const (
	DefaultMaxDepth       = 32
	DefaultMaxArrayLength = 1000
)

// Rules contiene reglas clave-valor de un campo (required, min, max, min_length, max_length, enum, pattern, item_type, item_rules, set, unique).
type Rules map[string]any

// Schema define un esquema de forma nativa en Go (clave de campo -> Field).
type Schema map[string]Field

// Field define tipos, reglas, valor por defecto, mensajes personalizados y subesquemas de un campo.
type Field struct {
	Types      []string          `json:"type"`
	Rules      Rules             `json:"rules,omitempty"`
	Default    any               `json:"default,omitempty"`
	HasDefault bool              `json:"-"`
	Messages   map[string]string `json:"messages,omitempty"`
	Schema     Schema            `json:"schema,omitempty"`
	ItemSchema Schema            `json:"item_schema,omitempty"`
}

// CompiledSchema es un esquema validado, precompilado e inmutable (seguro para uso concurrente).
type CompiledSchema struct {
	v      *Validator
	keys   []string
	fields map[string]*compiledField
}

type compiledField struct {
	types       []string
	allowsNull  bool
	required    bool
	rules       Rules
	hasDefault  bool
	defaultVal  any
	messages    map[string]string
	schema      *CompiledSchema
	itemSchema  *CompiledSchema
	pattern     *regexp.Regexp
	itemType    string
	itemRules   Rules
	itemPattern *regexp.Regexp
}

// Compile valida y compila un esquema desde Schema, map[string]any, []byte JSON o string JSON.
func (v *Validator) Compile(raw any) (*CompiledSchema, map[string]string) {
	errs := make(map[string]string)
	var cs *CompiledSchema

	switch s := raw.(type) {
	case *CompiledSchema:
		if s == nil {
			errs["$schema"] = v.schemaMsg("schema_invalid", nil)
			return nil, errs
		}
		return s, nil
	case Schema:
		if len(s) == 0 {
			errs["$schema"] = v.schemaMsg("schema_empty", nil)
			return nil, errs
		}
		cs = v.compileNativeSchema(s, "", 1, errs)
	default:
		m, ok := decodeToMap(raw)
		if !ok {
			errs["$schema"] = v.schemaMsg("schema_invalid", nil)
			return nil, errs
		}
		if len(m) == 0 {
			errs["$schema"] = v.schemaMsg("schema_empty", nil)
			return nil, errs
		}
		cs = v.compileMapSchema(m, "", 1, errs)
	}

	if len(errs) > 0 {
		return nil, errs
	}
	return cs, nil
}

// MustCompile compila raw o entra en panic si el esquema contiene errores.
func (v *Validator) MustCompile(raw any) *CompiledSchema {
	cs, errs := v.Compile(raw)
	if len(errs) > 0 {
		panic(fmt.Sprintf("schemavalidator: invalid schema: %v", errs))
	}
	return cs
}

func (v *Validator) compileNativeSchema(s Schema, prefix string, depth int, errs map[string]string) *CompiledSchema {
	if depth > v.maxDepth {
		errs[orDefault(prefix, "$schema")] = v.schemaMsg("schema_max_depth", Rules{"max": v.maxDepth})
		return nil
	}
	keys := sortedKeys(s)
	fields := make(map[string]*compiledField, len(keys))
	for _, key := range keys {
		path := joinPath(prefix, key)
		if strings.TrimSpace(key) == "" {
			errs[path] = v.schemaMsg("schema_field_empty", nil)
			continue
		}
		f := s[key]
		hasDef := f.HasDefault || f.Default != nil
		cf := v.compileField(f.Types, f.Rules, hasDef, f.Default, f.Messages, f.Schema, f.ItemSchema, path, depth, errs)
		if cf != nil {
			fields[key] = cf
		}
	}
	return &CompiledSchema{v: v, keys: keys, fields: fields}
}

func (v *Validator) compileMapSchema(rawMap map[string]any, prefix string, depth int, errs map[string]string) *CompiledSchema {
	if depth > v.maxDepth {
		errs[orDefault(prefix, "$schema")] = v.schemaMsg("schema_max_depth", Rules{"max": v.maxDepth})
		return nil
	}
	keys := sortedKeys(rawMap)
	fields := make(map[string]*compiledField, len(keys))
	for _, key := range keys {
		path := joinPath(prefix, key)
		if strings.TrimSpace(key) == "" {
			errs[path] = v.schemaMsg("schema_field_empty", nil)
			continue
		}
		fm, ok := rawMap[key].(map[string]any)
		if !ok || fm == nil {
			errs[path] = v.schemaMsg("schema_field_object", nil)
			continue
		}
		if cf := v.compileFieldFromMap(fm, path, depth, errs); cf != nil {
			fields[key] = cf
		}
	}
	return &CompiledSchema{v: v, keys: keys, fields: fields}
}

func (v *Validator) compileFieldFromMap(fm map[string]any, path string, depth int, errs map[string]string) *compiledField {
	rawType, hasType := fm["type"]
	if !hasType || rawType == nil {
		errs[path+".type"] = v.schemaMsg("schema_type_required", nil)
		return nil
	}
	types, ok := extractTypeList(rawType)
	if !ok {
		errs[path+".type"] = v.schemaMsg("schema_type_invalid", nil)
		return nil
	}

	var rules Rules
	if rawRules, exists := fm["rules"]; exists && rawRules != nil {
		rm, ok := rawRules.(map[string]any)
		if !ok {
			errs[path+".rules"] = v.schemaMsg("schema_rules_object", nil)
			return nil
		}
		rules = Rules(rm)
	}

	defVal, hasDef := fm["default"]

	var msgs map[string]string
	if rawMsgs, exists := fm["messages"]; exists && rawMsgs != nil {
		mm, ok := toStringMap(rawMsgs)
		if !ok {
			errs[path+".messages"] = v.schemaMsg("schema_messages_map", nil)
			return nil
		}
		msgs = mm
	}

	return v.compileField(types, rules, hasDef, defVal, msgs, fm["schema"], fm["item_schema"], path, depth, errs)
}

func (v *Validator) compileField(
	rawTypes []string,
	rules Rules,
	hasDefault bool,
	defaultVal any,
	messages map[string]string,
	rawSub any,
	rawItemSub any,
	path string,
	depth int,
	errs map[string]string,
) *compiledField {
	before := len(errs)
	if len(rawTypes) == 0 {
		errs[path+".type"] = v.schemaMsg("schema_type_required", nil)
		return nil
	}

	cf := &compiledField{
		rules:      rules,
		hasDefault: hasDefault,
		defaultVal: cloneValue(defaultVal),
		messages:   messages,
	}

	hasObject := false
	hasArray := false
	for _, rawT := range rawTypes {
		t := strings.TrimSpace(rawT)
		if t == "" {
			errs[path+".type"] = v.schemaMsg("schema_type_invalid", nil)
			continue
		}
		if strings.EqualFold(t, "null") {
			cf.allowsNull = true
			continue
		}
		if !v.hasType(t) {
			errs[path+".type"] = v.schemaMsg("schema_type_unknown", Rules{"param": t})
			continue
		}
		if t == "object" {
			hasObject = true
		}
		if t == "array" {
			hasArray = true
		}
		if !slices.Contains(cf.types, t) {
			cf.types = append(cf.types, t)
		}
	}
	if len(cf.types) == 0 && len(errs) == before {
		errs[path+".type"] = v.schemaMsg("schema_type_only_null", nil)
	}

	if rules != nil {
		v.compileRules(cf, hasArray, path+".rules", errs)
	}

	if !isNilOrEmptySchema(rawSub) {
		if !hasObject {
			errs[path+".schema"] = v.schemaMsg("schema_sub_requires_object", nil)
		} else {
			cf.schema = v.compileNestedSchema(rawSub, path, path+".schema", depth+1, errs)
		}
	}

	if !isNilOrEmptySchema(rawItemSub) {
		if !hasArray {
			errs[path+".item_schema"] = v.schemaMsg("schema_item_requires_array", nil)
		} else if cf.itemType != "" && cf.itemType != "object" {
			errs[path+".item_schema"] = v.schemaMsg("schema_item_requires_object_type", nil)
		} else {
			cf.itemSchema = v.compileNestedSchema(rawItemSub, path, path+".item_schema", depth+1, errs)
		}
	}

	if len(errs) > before {
		return nil
	}
	return cf
}

func (v *Validator) compileNestedSchema(raw any, dataPrefix, errPath string, depth int, errs map[string]string) *CompiledSchema {
	switch s := raw.(type) {
	case Schema:
		if len(s) == 0 {
			errs[errPath] = v.schemaMsg("schema_sub_empty", nil)
			return nil
		}
		return v.compileNativeSchema(s, dataPrefix, depth, errs)
	case map[string]any:
		if len(s) == 0 {
			errs[errPath] = v.schemaMsg("schema_sub_empty", nil)
			return nil
		}
		return v.compileMapSchema(s, dataPrefix, depth, errs)
	default:
		errs[errPath] = v.schemaMsg("schema_sub_empty", nil)
		return nil
	}
}

func (v *Validator) compileRules(cf *compiledField, hasArray bool, rulePath string, errs map[string]string) {
	r := cf.rules
	if req, exists := r["required"]; exists && req != nil {
		b, ok := req.(bool)
		if !ok {
			errs[rulePath+".required"] = v.schemaMsg("schema_rule_bool", Rules{"param": "required"})
		} else {
			cf.required = b
		}
	}

	cf.pattern = v.validateRuleConstraints(r, rulePath, errs)

	if hasArray {
		if maxL, ok := toExactInt64(r["max_length"]); ok && maxL > v.maxArrayLen {
			errs[rulePath+".max_length"] = v.schemaMsg("schema_array_limit", Rules{"param": "max_length", "max": v.maxArrayLen})
		}
		if minL, ok := toExactInt64(r["min_length"]); ok && minL > v.maxArrayLen {
			errs[rulePath+".min_length"] = v.schemaMsg("schema_array_limit", Rules{"param": "min_length", "max": v.maxArrayLen})
		}
	}

	if it, exists := r["item_type"]; exists && it != nil {
		itStr, ok := it.(string)
		if !ok || !v.hasType(itStr) {
			errs[rulePath+".item_type"] = v.schemaMsg("schema_type_unknown", Rules{"param": fmt.Sprint(it)})
		} else {
			cf.itemType = itStr
		}
	}

	if rawIR, exists := r["item_rules"]; exists && rawIR != nil {
		var ir Rules
		switch m := rawIR.(type) {
		case Rules:
			ir = m
		case map[string]any:
			ir = Rules(m)
		default:
			errs[rulePath+".item_rules"] = v.schemaMsg("schema_rules_object", nil)
			return
		}
		cf.itemRules = ir
		cf.itemPattern = v.validateRuleConstraints(ir, rulePath+".item_rules", errs)
	}
}

func (v *Validator) validateRuleConstraints(r Rules, rulePath string, errs map[string]string) *regexp.Regexp {
	var compiled *regexp.Regexp

	if uniq, exists := r["unique"]; exists && uniq != nil {
		if _, ok := uniq.(bool); !ok {
			errs[rulePath+".unique"] = v.schemaMsg("schema_rule_bool", Rules{"param": "unique"})
		}
	}
	if enumRaw, exists := r["enum"]; exists && enumRaw != nil {
		if list, ok := toAnySlice(enumRaw); !ok || len(list) == 0 {
			errs[rulePath+".enum"] = v.schemaMsg("schema_rule_array", Rules{"param": "enum"})
		}
	}
	if setRaw, exists := r["set"]; exists && setRaw != nil {
		if list, ok := toAnySlice(setRaw); !ok || len(list) == 0 {
			errs[rulePath+".set"] = v.schemaMsg("schema_rule_array", Rules{"param": "set"})
		}
	}
	if pat, exists := r["pattern"]; exists && pat != nil {
		patStr, ok := pat.(string)
		if !ok || patStr == "" {
			errs[rulePath+".pattern"] = v.schemaMsg("schema_rule_pattern", nil)
		} else if re, err := compileRegexPattern(patStr); err != nil {
			errs[rulePath+".pattern"] = v.schemaMsg("schema_rule_pattern", nil)
		} else {
			compiled = re
		}
	}

	minL, hasMinL := r["min_length"]
	maxL, hasMaxL := r["max_length"]
	var minN, maxN int64
	okMinL, okMaxL := false, false
	if hasMinL && minL != nil {
		minN, okMinL = toExactInt64(minL)
		if !okMinL || minN < 0 {
			errs[rulePath+".min_length"] = v.schemaMsg("schema_rule_nonneg_int", Rules{"param": "min_length"})
		}
	}
	if hasMaxL && maxL != nil {
		maxN, okMaxL = toExactInt64(maxL)
		if !okMaxL || maxN < 0 {
			errs[rulePath+".max_length"] = v.schemaMsg("schema_rule_nonneg_int", Rules{"param": "max_length"})
		}
	}
	if okMinL && okMaxL && minN >= 0 && maxN >= 0 && minN > maxN {
		errs[rulePath+".max_length"] = v.schemaMsg("schema_rule_range", Rules{"min": "min_length", "max": "max_length"})
	}

	minV, hasMin := r["min"]
	maxV, hasMax := r["max"]
	okMin, okMax := false, false
	if hasMin && minV != nil {
		_, okMin = toFloat64(minV)
		if !okMin {
			errs[rulePath+".min"] = v.schemaMsg("schema_rule_number", Rules{"param": "min"})
		}
	}
	if hasMax && maxV != nil {
		_, okMax = toFloat64(maxV)
		if !okMax {
			errs[rulePath+".max"] = v.schemaMsg("schema_rule_number", Rules{"param": "max"})
		}
	}
	if okMin && okMax {
		if c, ok := compareNumbers(minV, maxV); ok && c > 0 {
			errs[rulePath+".max"] = v.schemaMsg("schema_rule_range", Rules{"min": "min", "max": "max"})
		}
	}

	return compiled
}

// compileRegexPattern soporta RE2 de Go y patrones estilo PHP "/.../flags" (ignorando 'u' ya que RE2 es UTF-8).
func compileRegexPattern(raw string) (*regexp.Regexp, error) {
	expr := raw
	if len(raw) >= 2 && raw[0] == '/' {
		if last := strings.LastIndexByte(raw[1:], '/'); last >= 0 {
			body := raw[1 : last+1]
			flags := raw[last+2:]
			var goFlags strings.Builder
			valid := true
			for i := 0; i < len(flags); i++ {
				switch flags[i] {
				case 'i', 'm', 's', 'U':
					goFlags.WriteByte(flags[i])
				case 'u':
					// RE2 opera en UTF-8 por defecto.
				default:
					valid = false
				}
			}
			if valid {
				if goFlags.Len() > 0 {
					expr = "(?" + goFlags.String() + ")" + body
				} else {
					expr = body
				}
			}
		}
	}
	return regexp.Compile(expr)
}

func extractTypeList(raw any) ([]string, bool) {
	switch v := raw.(type) {
	case string:
		t := strings.TrimSpace(v)
		if t == "" {
			return nil, false
		}
		return []string{t}, true
	case []string:
		if len(v) == 0 {
			return nil, false
		}
		return v, true
	case []any:
		if len(v) == 0 {
			return nil, false
		}
		out := make([]string, len(v))
		for i, elem := range v {
			s, ok := elem.(string)
			if !ok {
				return nil, false
			}
			out[i] = s
		}
		return out, true
	default:
		return nil, false
	}
}

func decodeToMap(raw any) (map[string]any, bool) {
	switch v := raw.(type) {
	case map[string]any:
		return v, v != nil
	case []byte:
		return unmarshalJSONMap(v)
	case string:
		return unmarshalJSONMap([]byte(v))
	default:
		return nil, false
	}
}

func unmarshalJSONMap(b []byte) (map[string]any, bool) {
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil || m == nil {
		return nil, false
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, false
	}
	return m, true
}

func toStringMap(raw any) (map[string]string, bool) {
	switch m := raw.(type) {
	case map[string]string:
		return m, m != nil
	case map[string]any:
		out := make(map[string]string, len(m))
		for k, val := range m {
			s, ok := val.(string)
			if !ok {
				return nil, false
			}
			out[k] = s
		}
		return out, true
	default:
		return nil, false
	}
}

func isNilOrEmptySchema(raw any) bool {
	if raw == nil {
		return true
	}
	if s, ok := raw.(Schema); ok && s == nil {
		return true
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func orDefault(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}
