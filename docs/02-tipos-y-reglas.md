# 2. Tipos y reglas

Todos los tipos aceptan la regla común `required` (`bool`). A continuación se listan los 8 tipos integrados y sus reglas propias.

## `string`

```json
{
  "codigo": {
    "type": "string",
    "rules": {
      "required": true,
      "min_length": 3,
      "max_length": 20,
      "enum": ["A01", "B02"],
      "pattern": "^[A-Z]\\d{2}$"
    }
  }
}
```

| Regla | Tipo | Qué valida |
| :--- | :--- | :--- |
| `min_length` | `int` | Cantidad mínima de caracteres (Unicode). |
| `max_length` | `int` | Cantidad máxima de caracteres (Unicode). |
| `enum` | `[]string` | Lista de valores permitidos (exactos). |
| `pattern` | `string` | Expresión regular (acepta formato estándar y `/.../flags` de PHP). |

## `uuid`

Valida formato UUID estándar y **normaliza el valor a minúsculas** en `Data()`.

```json
{ "id": { "type": "uuid", "rules": { "required": true } } }
```

## `int`

Acepta números enteros exactos (`int64`). Rechaza decimales (`1.5`), texto (`"10"`) y booleanos.

```json
{ "edad": { "type": "int", "rules": { "min": 0, "max": 120, "enum": [18, 21, 30] } } }
```

| Regla | Tipo | Qué valida |
| :--- | :--- | :--- |
| `min` | número | Valor mínimo permitido. |
| `max` | número | Valor máximo permitido. |
| `enum` | `[]int` | Lista de valores permitidos. |

## `float`

Acepta números decimales o enteros (normalizados a `float64`). Acepta `min`, `max` y `enum`.

```json
{ "precio": { "type": "float", "rules": { "min": 0.01, "max": 9999.99 } } }
```

## `number`

Acepta tanto enteros como decimales (conserva `int64` si es entero exacto, o `float64` si tiene decimales). Acepta `min`, `max` y `enum`.

```json
{ "total": { "type": "number", "rules": { "min": 0 } } }
```

## `bool`

Acepta únicamente `true` o `false`. Rechaza `0`, `1` o `"true"`.

```json
{ "activo": { "type": "bool", "rules": { "required": true } } }
```

## `object`

Acepta un objeto JSON (`map[string]any`). Rechaza arreglos, `null` y escalares. Si quieres validar sus propiedades internas, añade la clave `schema` (ver siguiente guía).

```json
{ "metadata": { "type": "object" } }
```

## `array`

Acepta una lista secuencial (`[]any`). Rechaza objetos JSON.

```json
{
  "etiquetas": {
    "type": "array",
    "rules": {
      "min_length": 1,
      "max_length": 10,
      "item_type": "string",
      "item_rules": { "min_length": 2 },
      "set": ["go", "js", "php"],
      "unique": true
    }
  }
}
```

| Regla | Tipo | Qué valida |
| :--- | :--- | :--- |
| `min_length` | `int` | Cantidad mínima de elementos. |
| `max_length` | `int` | Cantidad máxima de elementos (tope por defecto: `1000`). |
| `item_type` | `string` | Tipo esperado para cada elemento (incluye tipos personalizados). |
| `item_rules` | `object` | Reglas aplicadas a cada elemento según `item_type`. |
| `set` | `array` | Conjunto de valores permitidos para los elementos. |
| `unique` | `bool` | Exige que no haya elementos repetidos. |

---

Siguiente: [3. Anidamiento y tipos múltiples →](03-anidamiento-y-multitipo.md)
