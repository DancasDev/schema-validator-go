package schemavalidator

import (
	"maps"
	"strconv"
	"strings"
)

// Result contiene el resultado inmutable de validar un payload contra un CompiledSchema.
type Result struct {
	errors map[string]string
	data   map[string]any
}

// IsValid indica si la validación pasó sin errores.
func (r *Result) IsValid() bool {
	return r != nil && len(r.errors) == 0
}

// Errors devuelve una copia de los errores indexados por ruta con puntos.
func (r *Result) Errors() map[string]string {
	if r == nil || len(r.errors) == 0 {
		return map[string]string{}
	}
	return maps.Clone(r.errors)
}

// Error devuelve el mensaje de error para path, o "" si no existe.
func (r *Result) Error(path string) string {
	if r == nil {
		return ""
	}
	return r.errors[path]
}

// HasError indica si path tiene un error registrado.
func (r *Result) HasError(path string) bool {
	if r == nil {
		return false
	}
	_, ok := r.errors[path]
	return ok
}

// Data devuelve el mapa de datos saneados (solo campos declarados y válidos).
func (r *Result) Data() map[string]any {
	if r == nil || r.data == nil {
		return map[string]any{}
	}
	return r.data
}

// Get recupera un valor anidado de Data usando notación por puntos (ej. "items.0.name").
func (r *Result) Get(path string) (any, bool) {
	if r == nil || r.data == nil || path == "" {
		return nil, false
	}
	var curr any = r.data
	for _, seg := range strings.Split(path, ".") {
		switch node := curr.(type) {
		case map[string]any:
			val, ok := node[seg]
			if !ok {
				return nil, false
			}
			curr = val
		case []any:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, false
			}
			curr = node[idx]
		default:
			return nil, false
		}
	}
	return curr, true
}

// ToMap serializa el resultado como {"valid": bool, "errors": map, "data": map}.
func (r *Result) ToMap() map[string]any {
	return map[string]any{
		"valid":  r.IsValid(),
		"errors": r.Errors(),
		"data":   r.Data(),
	}
}
