# 5. Tipos personalizados y límites

## Registrar un tipo propio (`WithType`)

Puedes registrar cualquier tipo nuevo al crear el `Validator`. La función recibe el valor, las reglas del campo, la ruta actual y `msg(codigo)` para resolver mensajes:

```go
v := schemavalidator.New(
	schemavalidator.WithType("i18n", func(value any, rules schemavalidator.Rules, path string, msg func(string) string) (any, string) {
		m, ok := value.(map[string]any)
		if !ok || len(m) == 0 {
			return nil, msg("i18n")
		}
		for _, val := range m {
			if _, ok := val.(string); !ok {
				return nil, msg("i18n")
			}
		}
		return m, "" // valor normalizado, sin error
	}),
	schemavalidator.WithMessages(map[string]string{
		"i18n": "Debe ser un mapa de traducciones válido.",
	}),
)
```

- Devuelve `(valorNormalizado, "")` cuando es válido.
- Devuelve `(nil, mensaje)` cuando falla.

Los tipos registrados con `WithType` funcionan tanto directamente (`"type": "i18n"`) como dentro de arreglos (`"type": "array", "rules": {"item_type": "i18n"}`).

## Límites de seguridad integrados

Para proteger la API contra payloads abusivos, el validador aplica límites por defecto que puedes ajustar al construirlo:

| Opción | Por defecto | Qué controla |
| :--- | :---: | :--- |
| `WithMaxArrayLength(n)` | `1000` | Cantidad máxima de elementos en cualquier `array`. |
| `WithMaxDepth(n)` | `32` | Profundidad máxima de anidamiento al compilar y validar. |

```go
v := schemavalidator.New(
	schemavalidator.WithMaxArrayLength(200),
	schemavalidator.WithMaxDepth(10),
)
```

---

Volver al [inicio](../README.md).
