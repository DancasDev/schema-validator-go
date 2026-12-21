# 1. Conceptos básicos

## Estructura de un campo

Todo campo en un esquema comparte cuatro propiedades:

| Propiedad | Obligatoria | Para qué sirve |
| :--- | :---: | :--- |
| `type` | Sí | Tipo esperado (o lista de tipos). |
| `rules` | No | Reglas de validación según el tipo. |
| `default` | No | Valor usado cuando el campo no viene en los datos. |
| `messages` | No | Mensajes de error propios de este campo. |

> `object` añade además la clave `schema` y `array` añade `item_schema`. Se ven en [Anidamiento y tipos múltiples](03-anidamiento-y-multitipo.md).

## Compilar una vez, validar muchas veces

Puedes pasar el esquema como JSON (`string` o `[]byte`), `map[string]any` o `schemavalidator.Schema`.

```go
v := schemavalidator.New()

// Ideal cuando el esquema viene de base de datos o de un usuario:
compiled, errs := v.Compile(rawSchemaJSON)
if len(errs) > 0 {
	// El esquema en sí tiene errores de definición (ej. tipo desconocido o min > max)
}

res := compiled.Validate(rawPayloadJSON)
```

Si solo quieres validar al vuelo sin guardar el esquema compilado, usa el atajo:

```go
res := v.Validate(rawPayloadJSON, rawSchemaJSON)
```

## Datos limpios (solo lo declarado)

`res.Data()` únicamente contiene los campos definidos en el esquema **que pasaron la validación**:

- Cualquier campo extra en la entrada se descarta.
- Si un campo falla (o un objeto/arreglo tiene un hijo con error), ese campo no entra en `res.Data()`.

## Valores por defecto (`default`)

Cuando una clave no viene en los datos de entrada, se aplica `default` (incluso si es `0`, `false` o `""`):

```json
{
  "activo": { "type": "bool", "default": false },
  "pagina": { "type": "int",  "default": 1, "rules": { "min": 1 } }
}
```

El valor por defecto **también se valida**. Si no cumple el tipo o las reglas del campo, produce error.

> En Go nativo (`schemavalidator.Field`), si el valor por defecto es el valor cero (`0`, `false`, `""`), marca `HasDefault: true`. Desde JSON se detecta automáticamente.

## Modo estricto con `null` y `""`

La librería es estricta para evitar sorpresas con JSON:

| Campo | Entrada | Resultado |
| :--- | :--- | :--- |
| `{"type": "string"}` | `""` | ✅ válido (`Data()` contiene `""`) |
| `{"type": "string", "rules": {"min_length": 2}}` | `""` | ❌ inválido (`string_min_length`) |
| `{"type": "string", "rules": {"required": true}}` | `""` | ❌ inválido (`required`) |
| `{"type": "int"}` | `""` | ❌ inválido (`int`) |
| `{"type": "string"}` | `null` | ❌ inválido (`string`) |
| `{"type": ["string", "null"]}` | `null` | ✅ válido (`Data()` contiene `nil`) |
| `{"type": ["string", "null"], "rules": {"required": true}}` | `null` | ❌ inválido (`required`) |

Valores como `0`, `false`, `[]` y `{}` **sí cuentan como presentes** cuando `required: true`.

---

Siguiente: [2. Tipos y reglas →](02-tipos-y-reglas.md)
