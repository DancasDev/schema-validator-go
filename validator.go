package schemavalidator

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var uuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var builtinTypeNames = map[string]bool{
	"string": true,
	"int":    true,
	"float":  true,
	"number": true,
	"bool":   true,
	"uuid":   true,
	"array":  true,
	"object": true,
}

// TypeFunc valida un valor no nulo para un tipo personalizado.
// Devuelve (valorNormalizado, "") si es válido, o (nil, mensajeError) si falla.
type TypeFunc func(value any, rules Rules, path string, msg func(code string) string) (any, string)

// Option configura una instancia de Validator al construirse.
type Option func(*Validator)

// WithMessages sobrescribe o agrega plantillas de mensajes de error por código.
func WithMessages(messages map[string]string) Option {
	return func(v *Validator) {
		for k, msg := range messages {
			if k != "" && msg != "" {
				v.messages[k] = msg
			}
		}
	}
}

// WithType registra o sobrescribe un validador de tipo personalizado.
func WithType(name string, fn TypeFunc) Option {
	return func(v *Validator) {
		name = strings.TrimSpace(name)
		if name != "" && fn != nil {
			v.customTypes[name] = fn
		}
	}
}

// WithMaxArrayLength cambia el límite máximo por defecto de elementos en arreglos (1000).
func WithMaxArrayLength(max int) Option {
	return func(v *Validator) {
		if max > 0 {
			v.maxArrayLen = int64(max)
		}
	}
}

// WithMaxDepth cambia el límite máximo de anidamiento de esquemas y datos (32).
func WithMaxDepth(max int) Option {
	return func(v *Validator) {
		if max > 0 {
			v.maxDepth = max
		}
	}
}

// Validator es inmutable y seguro para uso concurrente.
type Validator struct {
	customTypes map[string]TypeFunc
	messages    map[string]string
	maxArrayLen int64
	maxDepth    int
}

// New crea un Validator con tipos integrados y mensajes predeterminados en español.
func New(opts ...Option) *Validator {
	v := &Validator{
		customTypes: make(map[string]TypeFunc),
		messages:    maps.Clone(defaultMessages),
		maxArrayLen: DefaultMaxArrayLength,
		maxDepth:    DefaultMaxDepth,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(v)
		}
	}
	return v
}

func (v *Validator) hasType(name string) bool {
	return builtinTypeNames[name] || v.customTypes[name] != nil
}

// Validate compila rawSchema (si no es *CompiledSchema) y valida rawData contra él.
func (v *Validator) Validate(rawData any, rawSchema any) *Result {
	compiled, schemaErrs := v.Compile(rawSchema)
	if len(schemaErrs) > 0 {
		return &Result{errors: schemaErrs, data: map[string]any{}}
	}
	return compiled.Validate(rawData)
}

// Validate valida y sanea rawData (map[string]any, []byte JSON o string JSON) contra el esquema compilado.
func (cs *CompiledSchema) Validate(rawData any) *Result {
	if cs == nil || cs.v == nil {
		return &Result{
			errors: map[string]string{"$schema": defaultMessages["schema_invalid"]},
			data:   map[string]any{},
		}
	}
	dataMap, ok := decodeToMap(rawData)
	if !ok {
		return &Result{
			errors: map[string]string{"$root": cs.v.resolveMessage("object", nil, nil)},
			data:   map[string]any{},
		}
	}
	errs := make(map[string]string)
	resolved := make(map[string]any, len(cs.keys))
	cs.validateMap(dataMap, resolved, "", 1, errs)
	return &Result{errors: errs, data: resolved}
}

func (cs *CompiledSchema) validateMap(data map[string]any, resolved map[string]any, prefix string, depth int, errs map[string]string) {
	if depth > cs.v.maxDepth {
		errs[orDefault(prefix, "$root")] = cs.v.resolveMessage("max_depth", nil, Rules{"max": cs.v.maxDepth})
		return
	}
	for _, key := range cs.keys {
		cs.v.validateField(key, data, cs.fields[key], resolved, prefix, depth, errs)
	}
}

func (v *Validator) validateField(key string, data map[string]any, cf *compiledField, resolved map[string]any, prefix string, depth int, errs map[string]string) {
	path := joinPath(prefix, key)

	value, isPresent := data[key]
	if !isPresent {
		if cf.hasDefault {
			value = cloneValue(cf.defaultVal)
		} else {
			if cf.required {
				errs[path] = v.resolveMessage("required", cf.messages, cf.rules)
			}
			return
		}
	}

	if value == nil {
		if cf.required {
			errs[path] = v.resolveMessage("required", cf.messages, cf.rules)
			return
		}
		if cf.allowsNull {
			resolved[key] = nil
			return
		}
		// Modo estricto: null sin "null" en type produce error de tipo.
		if len(cf.types) > 1 {
			errs[path] = v.resolveTypeMismatch(strings.Join(cf.types, ", "), cf.messages)
		} else {
			errs[path] = v.resolveMessage(cf.types[0], cf.messages, cf.rules)
		}
		return
	}

	if cf.required {
		if s, isStr := value.(string); isStr && s == "" {
			errs[path] = v.resolveMessage("required", cf.messages, cf.rules)
			return
		}
	}

	// Objeto anidado con subesquema
	if cf.schema != nil {
		if objMap, ok := value.(map[string]any); ok {
			before := len(errs)
			nested := make(map[string]any, len(cf.schema.keys))
			cf.schema.validateMap(objMap, nested, path, depth+1, errs)
			if len(errs) == before {
				resolved[key] = nested
			}
			return
		}
	}

	// Arreglo con item_schema (unifica límites, validación de items y unique)
	if cf.itemSchema != nil {
		if list, ok := toAnySlice(value); ok {
			if norm, ok := v.validateObjectArray(list, cf, path, depth, errs); ok {
				resolved[key] = norm
			}
			return
		}
	}

	var firstErr, bestErr string
	for _, t := range cf.types {
		norm, errMsg := v.validateTyped(t, value, cf.rules, cf.pattern, cf.itemType, cf.itemRules, cf.itemPattern, cf.messages, path)
		if errMsg == "" {
			resolved[key] = norm
			return
		}
		if firstErr == "" {
			firstErr = errMsg
		}
		if errMsg != v.resolveMessage(t, cf.messages, cf.rules) {
			bestErr = errMsg
		}
	}

	switch {
	case bestErr != "":
		errs[path] = bestErr
	case len(cf.types) > 1:
		errs[path] = v.resolveTypeMismatch(strings.Join(cf.types, ", "), cf.messages)
	case firstErr != "":
		errs[path] = firstErr
	default:
		errs[path] = v.resolveMessage("unknown", cf.messages, cf.rules)
	}
}

func (v *Validator) validateObjectArray(list []any, cf *compiledField, path string, depth int, errs map[string]string) ([]any, bool) {
	if errMsg := v.checkArrayBounds(int64(len(list)), cf.rules, cf.messages); errMsg != "" {
		errs[path] = errMsg
		return nil, false
	}

	before := len(errs)
	items := make([]any, 0, len(list))
	for i, rawItem := range list {
		itemPath := fmt.Sprintf("%s.%d", path, i)
		itemMap, ok := rawItem.(map[string]any)
		if !ok || itemMap == nil {
			errs[itemPath] = v.resolveMessage("object", cf.messages, cf.rules)
			continue
		}
		itemResolved := make(map[string]any, len(cf.itemSchema.keys))
		cf.itemSchema.validateMap(itemMap, itemResolved, itemPath, depth+1, errs)
		items = append(items, itemResolved)
	}

	if len(errs) > before {
		return nil, false
	}
	if unique, _ := cf.rules["unique"].(bool); unique && !areItemsUnique(items) {
		errs[path] = v.resolveMessage("array_unique", cf.messages, cf.rules)
		return nil, false
	}
	return items, true
}

func (v *Validator) validateTyped(
	typeName string,
	value any,
	rules Rules,
	pattern *regexp.Regexp,
	itemType string,
	itemRules Rules,
	itemPattern *regexp.Regexp,
	fieldMsgs map[string]string,
	path string,
) (any, string) {
	msg := func(code string) string {
		return v.resolveMessage(code, fieldMsgs, rules)
	}

	if customFn := v.customTypes[typeName]; customFn != nil {
		return customFn(value, rules, path, msg)
	}

	switch typeName {
	case "string":
		s, ok := value.(string)
		if !ok {
			return nil, msg("string")
		}
		length := int64(utf8.RuneCountInString(s))
		if minL, ok := toExactInt64(rules["min_length"]); ok && length < minL {
			return nil, msg("string_min_length")
		}
		if maxL, ok := toExactInt64(rules["max_length"]); ok && length > maxL {
			return nil, msg("string_max_length")
		}
		if enumRaw, ok := rules["enum"]; ok && enumRaw != nil {
			enumList, ok := toAnySlice(enumRaw)
			if !ok || !sliceContainsString(enumList, s) {
				return nil, msg("string_enum")
			}
		}
		if pattern != nil && !pattern.MatchString(s) {
			return nil, msg("string_pattern")
		}
		return s, ""

	case "uuid":
		s, ok := value.(string)
		if !ok || !uuidRegex.MatchString(s) {
			return nil, msg("uuid")
		}
		return strings.ToLower(s), ""

	case "int":
		n, ok := toExactInt64(value)
		if !ok {
			return nil, msg("int")
		}
		if minV, ok := rules["min"]; ok && minV != nil {
			if c, ok := compareNumbers(n, minV); ok && c < 0 {
				return nil, msg("int_min")
			}
		}
		if maxV, ok := rules["max"]; ok && maxV != nil {
			if c, ok := compareNumbers(n, maxV); ok && c > 0 {
				return nil, msg("int_max")
			}
		}
		if enumRaw, ok := rules["enum"]; ok && enumRaw != nil {
			enumList, ok := toAnySlice(enumRaw)
			if !ok || !sliceContainsInt64(enumList, n) {
				return nil, msg("int_enum")
			}
		}
		return n, ""

	case "float":
		f, ok := toFloat64(value)
		if !ok {
			return nil, msg("float")
		}
		if minV, ok := rules["min"]; ok && minV != nil {
			if c, ok := compareNumbers(f, minV); ok && c < 0 {
				return nil, msg("float_min")
			}
		}
		if maxV, ok := rules["max"]; ok && maxV != nil {
			if c, ok := compareNumbers(f, maxV); ok && c > 0 {
				return nil, msg("float_max")
			}
		}
		if enumRaw, ok := rules["enum"]; ok && enumRaw != nil {
			enumList, ok := toAnySlice(enumRaw)
			if !ok || !sliceContainsNumber(enumList, f) {
				return nil, msg("float_enum")
			}
		}
		return f, ""

	case "number":
		if _, ok := toFloat64(value); !ok {
			return nil, msg("number")
		}
		if minV, ok := rules["min"]; ok && minV != nil {
			if c, ok := compareNumbers(value, minV); ok && c < 0 {
				return nil, msg("number_min")
			}
		}
		if maxV, ok := rules["max"]; ok && maxV != nil {
			if c, ok := compareNumbers(value, maxV); ok && c > 0 {
				return nil, msg("number_max")
			}
		}
		if enumRaw, ok := rules["enum"]; ok && enumRaw != nil {
			enumList, ok := toAnySlice(enumRaw)
			if !ok || !sliceContainsNumber(enumList, value) {
				return nil, msg("number_enum")
			}
		}
		if i, ok := toExactInt64(value); ok {
			return i, ""
		}
		f, _ := toFloat64(value)
		return f, ""

	case "bool":
		b, ok := value.(bool)
		if !ok {
			return nil, msg("bool")
		}
		return b, ""

	case "object":
		m, ok := value.(map[string]any)
		if !ok || m == nil {
			return nil, msg("object")
		}
		return m, ""

	case "array":
		list, ok := toAnySlice(value)
		if !ok {
			return nil, msg("array")
		}
		if errMsg := v.checkArrayBounds(int64(len(list)), rules, fieldMsgs); errMsg != "" {
			return nil, errMsg
		}

		normalized := make([]any, len(list))
		for i, item := range list {
			if item == nil {
				if itemType != "" {
					return nil, msg("array_item_type")
				}
				normalized[i] = nil
				continue
			}
			if itemType != "" {
				norm, errMsg := v.validateTyped(itemType, item, itemRules, itemPattern, "", nil, nil, fieldMsgs, path)
				if errMsg != "" {
					if errMsg == v.resolveMessage(itemType, fieldMsgs, itemRules) {
						return nil, msg("array_item_type")
					}
					return nil, errMsg
				}
				normalized[i] = norm
			} else {
				normalized[i] = item
			}
		}

		if setRaw, ok := rules["set"]; ok && setRaw != nil {
			setList, ok := toAnySlice(setRaw)
			if !ok {
				return nil, msg("array_set")
			}
			for _, item := range normalized {
				if !sliceContainsValue(setList, item) {
					return nil, msg("array_set")
				}
			}
		}

		if unique, _ := rules["unique"].(bool); unique && !areItemsUnique(normalized) {
			return nil, msg("array_unique")
		}

		return normalized, ""

	default:
		return nil, msg("unknown")
	}
}

func (v *Validator) checkArrayBounds(count int64, rules Rules, fieldMsgs map[string]string) string {
	if minL, ok := toExactInt64(rules["min_length"]); ok && count < minL {
		return v.resolveMessage("array_min_length", fieldMsgs, rules)
	}
	maxL := v.maxArrayLen
	if ruleMax, ok := toExactInt64(rules["max_length"]); ok && ruleMax >= 0 && ruleMax < maxL {
		maxL = ruleMax
	}
	if count > maxL {
		eff := Rules{"max_length": maxL}
		return v.resolveMessage("array_max_length", fieldMsgs, eff)
	}
	return ""
}

func (v *Validator) schemaMsg(code string, params Rules) string {
	return v.resolveMessage(code, nil, params)
}

func (v *Validator) resolveMessage(code string, fieldMsgs map[string]string, rules Rules) string {
	tmpl := fieldMsgs[code]
	if tmpl == "" {
		tmpl = v.messages[code]
	}
	if tmpl == "" {
		tmpl = defaultMessages[code]
	}
	if tmpl == "" {
		return "Error de validación."
	}
	return formatMessage(code, tmpl, rules)
}

func (v *Validator) resolveTypeMismatch(types string, fieldMsgs map[string]string) string {
	tmpl := fieldMsgs["type_mismatch"]
	if tmpl == "" {
		tmpl = v.messages["type_mismatch"]
	}
	if tmpl == "" {
		tmpl = defaultMessages["type_mismatch"]
	}
	return strings.ReplaceAll(tmpl, "{types}", types)
}

func formatMessage(code, tmpl string, rules Rules) string {
	if !strings.Contains(tmpl, "{") || len(rules) == 0 {
		return tmpl
	}
	var minStr, maxStr string
	if strings.HasSuffix(code, "_length") {
		minStr = firstNonNilString(rules, "min_length", "min")
		maxStr = firstNonNilString(rules, "max_length", "max")
	} else {
		minStr = firstNonNilString(rules, "min", "min_length")
		maxStr = firstNonNilString(rules, "max", "max_length")
	}
	paramStr := firstNonNilString(rules, "param", "item_type")

	valuesStr := ""
	if code == "array_set" {
		if list, ok := toAnySlice(rules["set"]); ok {
			valuesStr = joinSlice(list)
		}
	} else if list, ok := toAnySlice(rules["enum"]); ok {
		valuesStr = joinSlice(list)
	} else if list, ok := toAnySlice(rules["set"]); ok {
		valuesStr = joinSlice(list)
	}

	return strings.NewReplacer(
		"{min}", minStr,
		"{max}", maxStr,
		"{param}", paramStr,
		"{values}", valuesStr,
	).Replace(tmpl)
}

func firstNonNilString(r Rules, keys ...string) string {
	for _, k := range keys {
		if val, ok := r[k]; ok && val != nil {
			return fmt.Sprint(val)
		}
	}
	return ""
}

func joinSlice(list []any) string {
	parts := make([]string, len(list))
	for i, item := range list {
		parts[i] = fmt.Sprint(item)
	}
	return strings.Join(parts, ", ")
}

var defaultMessages = map[string]string{
	// Errores de validación de datos
	"required":          "Este campo es obligatorio.",
	"max_depth":         "Se excedió la profundidad máxima de anidamiento ({max}).",
	"object":            "Debe ser un objeto JSON válido.",
	"string":            "Debe ser una cadena de texto.",
	"string_min_length": "Debe tener al menos {min} caracteres.",
	"string_max_length": "Debe tener como máximo {max} caracteres.",
	"string_enum":       "Debe ser uno de los siguientes valores: {values}.",
	"string_pattern":    "El formato no es válido.",
	"uuid":              "Debe ser un UUID válido.",
	"int":               "Debe ser un número entero.",
	"int_min":           "Debe ser mayor o igual a {min}.",
	"int_max":           "Debe ser menor o igual a {max}.",
	"int_enum":          "Debe ser uno de los siguientes valores: {values}.",
	"float":             "Debe ser un número decimal.",
	"float_min":         "Debe ser mayor o igual a {min}.",
	"float_max":         "Debe ser menor o igual a {max}.",
	"float_enum":        "Debe ser uno de los siguientes valores: {values}.",
	"number":            "Debe ser un número válido.",
	"number_min":        "Debe ser mayor o igual a {min}.",
	"number_max":        "Debe ser menor o igual a {max}.",
	"number_enum":       "Debe ser uno de los siguientes valores: {values}.",
	"bool":              "Debe ser un valor booleano.",
	"array":             "Debe ser un arreglo.",
	"array_item_type":   "Todos los elementos deben ser de tipo {param}.",
	"array_min_length":  "Debe contener al menos {min} elementos.",
	"array_max_length":  "Debe contener como máximo {max} elementos.",
	"array_set":         "Contiene un valor no permitido (permitidos: {values}).",
	"array_unique":      "No debe contener elementos duplicados.",
	"type_mismatch":     "Debe ser de tipo: {types}.",

	// Errores de definición de esquema (Compile)
	"schema_invalid":                   "El esquema debe ser un objeto JSON no vacío.",
	"schema_empty":                     "El esquema debe declarar al menos un campo.",
	"schema_max_depth":                 "El esquema excede la profundidad máxima permitida ({max}).",
	"schema_field_empty":               "El nombre del campo en el esquema no puede estar vacío.",
	"schema_field_object":              "La definición del campo debe ser un objeto.",
	"schema_type_required":             "La propiedad 'type' es obligatoria.",
	"schema_type_invalid":              "La propiedad 'type' debe ser un string o arreglo de strings no vacío.",
	"schema_type_unknown":              "Tipo de dato desconocido '{param}'.",
	"schema_type_only_null":            "El campo debe declarar al menos un tipo distinto de null.",
	"schema_rules_object":              "La propiedad 'rules' debe ser un objeto.",
	"schema_messages_map":              "La propiedad 'messages' debe ser un mapa de strings.",
	"schema_sub_requires_object":       "La propiedad 'schema' solo es válida cuando el tipo incluye 'object'.",
	"schema_sub_empty":                 "El subesquema debe ser un objeto con al menos un campo.",
	"schema_item_requires_array":       "La propiedad 'item_schema' solo es válida cuando el tipo incluye 'array'.",
	"schema_item_requires_object_type": "La propiedad 'item_schema' requiere que 'item_type' sea 'object' o no esté definido.",
	"schema_array_limit":               "La regla '{param}' en 'array' no puede exceder el límite general ({max}).",
	"schema_rule_bool":                 "La regla '{param}' debe ser un booleano.",
	"schema_rule_array":                "La regla '{param}' debe ser un arreglo no vacío.",
	"schema_rule_pattern":              "La regla 'pattern' debe ser una expresión regular válida.",
	"schema_rule_nonneg_int":           "La regla '{param}' debe ser un entero >= 0.",
	"schema_rule_number":               "La regla '{param}' debe ser un número válido.",
	"schema_rule_range":                "La regla '{max}' no puede ser menor que '{min}'.",
}

// --- Helpers de conversión y comparación sin reflect ---

func toAnySlice(v any) ([]any, bool) {
	switch s := v.(type) {
	case []any:
		return s, s != nil
	case []string:
		return typedSliceToAny(s), s != nil
	case []int:
		return typedSliceToAny(s), s != nil
	case []int64:
		return typedSliceToAny(s), s != nil
	case []float64:
		return typedSliceToAny(s), s != nil
	case []bool:
		return typedSliceToAny(s), s != nil
	case []map[string]any:
		return typedSliceToAny(s), s != nil
	default:
		return nil, false
	}
}

func typedSliceToAny[T any](s []T) []any {
	out := make([]any, len(s))
	for i, elem := range s {
		out[i] = elem
	}
	return out
}

func toExactInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case int32:
		return int64(n), true
	case int16:
		return int64(n), true
	case int8:
		return int64(n), true
	case uint:
		if uint64(n) > math.MaxInt64 {
			return 0, false
		}
		return int64(n), true
	case uint64:
		if n > math.MaxInt64 {
			return 0, false
		}
		return int64(n), true
	case uint32:
		return int64(n), true
	case uint16:
		return int64(n), true
	case uint8:
		return int64(n), true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n || n < float64(math.MinInt64) || n >= 9223372036854775808.0 {
			return 0, false
		}
		return int64(n), true
	case float32:
		f := float64(n)
		if math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f || f < float64(math.MinInt64) || f >= 9223372036854775808.0 {
			return 0, false
		}
		return int64(f), true
	case json.Number:
		i, err := strconv.ParseInt(n.String(), 10, 64)
		return i, err == nil
	default:
		return 0, false
	}
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case float32:
		f := float64(n)
		return f, !math.IsNaN(f) && !math.IsInf(f, 0)
	case json.Number:
		f, err := n.Float64()
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	default:
		i, ok := toExactInt64(v)
		if !ok {
			return 0, false
		}
		return float64(i), true
	}
}

func compareNumbers(a, b any) (int, bool) {
	ia, okA := toExactInt64(a)
	ib, okB := toExactInt64(b)
	if okA && okB {
		return cmp.Compare(ia, ib), true
	}
	if okA {
		fb, ok := toFloat64(b)
		if !ok {
			return 0, false
		}
		return compareInt64Float64(ia, fb), true
	}
	if okB {
		fa, ok := toFloat64(a)
		if !ok {
			return 0, false
		}
		return -compareInt64Float64(ib, fa), true
	}
	fa, okFA := toFloat64(a)
	fb, okFB := toFloat64(b)
	if !okFA || !okFB {
		return 0, false
	}
	return cmp.Compare(fa, fb), true
}

func compareInt64Float64(i int64, f float64) int {
	if f >= 9223372036854775808.0 {
		return -1
	}
	if f < float64(math.MinInt64) {
		return 1
	}
	trunc := int64(math.Trunc(f))
	if c := cmp.Compare(i, trunc); c != 0 {
		return c
	}
	frac := f - math.Trunc(f)
	if frac > 0 {
		return -1
	}
	if frac < 0 {
		return 1
	}
	return 0
}

func sliceContainsString(list []any, target string) bool {
	for _, item := range list {
		if s, ok := item.(string); ok && s == target {
			return true
		}
	}
	return false
}

func sliceContainsInt64(list []any, target int64) bool {
	for _, item := range list {
		if n, ok := toExactInt64(item); ok && n == target {
			return true
		}
	}
	return false
}

func sliceContainsNumber(list []any, target any) bool {
	for _, item := range list {
		if c, ok := compareNumbers(item, target); ok && c == 0 {
			return true
		}
	}
	return false
}

func sliceContainsValue(list []any, target any) bool {
	for _, item := range list {
		if valuesEqual(item, target) {
			return true
		}
	}
	return false
}

func valuesEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if c, ok := compareNumbers(a, b); ok {
		return c == 0
	}
	if sa, ok := a.(string); ok {
		sb, okB := b.(string)
		return okB && sa == sb
	}
	if ba, ok := a.(bool); ok {
		bb, okB := b.(bool)
		return okB && ba == bb
	}
	rawA, errA := json.Marshal(a)
	rawB, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(rawA) == string(rawB)
}

type uniqueKey struct {
	kind uint8
	b    bool
	i    int64
	f    float64
	s    string
}

func areItemsUnique(list []any) bool {
	if len(list) <= 1 {
		return true
	}
	seen := make(map[uniqueKey]struct{}, len(list))
	for _, item := range list {
		var k uniqueKey
		switch {
		case item == nil:
			k = uniqueKey{kind: 0}
		case isBool(item):
			k = uniqueKey{kind: 1, b: item.(bool)}
		default:
			if i, ok := toExactInt64(item); ok {
				k = uniqueKey{kind: 2, i: i}
			} else if f, ok := toFloat64(item); ok {
				if math.Trunc(f) == f && f >= float64(math.MinInt64) && f < 9223372036854775808.0 {
					k = uniqueKey{kind: 2, i: int64(f)}
				} else {
					k = uniqueKey{kind: 3, f: f}
				}
			} else if s, ok := item.(string); ok {
				k = uniqueKey{kind: 4, s: s}
			} else if raw, err := json.Marshal(item); err == nil {
				k = uniqueKey{kind: 5, s: string(raw)}
			}
		}
		if _, dup := seen[k]; dup {
			return false
		}
		seen[k] = struct{}{}
	}
	return true
}

func isBool(v any) bool {
	_, ok := v.(bool)
	return ok
}

// cloneValue clona estructuras mutables al inyectar valores default para mantener CompiledSchema inmutable.
func cloneValue(v any) any {
	return cloneValueDepth(v, 0)
}

func cloneValueDepth(v any, depth int) any {
	if v == nil || depth > DefaultMaxDepth {
		return nil
	}
	switch val := v.(type) {
	case map[string]any:
		if val == nil {
			return nil
		}
		cp := make(map[string]any, len(val))
		for k, elem := range val {
			cp[k] = cloneValueDepth(elem, depth+1)
		}
		return cp
	case []any:
		if val == nil {
			return nil
		}
		cp := make([]any, len(val))
		for i, elem := range val {
			cp[i] = cloneValueDepth(elem, depth+1)
		}
		return cp
	case []string:
		return slices.Clone(val)
	default:
		return v
	}
}
