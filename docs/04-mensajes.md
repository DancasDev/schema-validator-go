# 4. Mensajes y traducciones

Todos los errores (tanto de `Validate` como de `Compile`) salen de un **código** con mensajes por defecto en **español**.

## Orden de prioridad

```text
1. Mensaje del campo (field.messages)
2. Mensaje de la instancia (WithMessages)
3. Mensaje por defecto en español
```

## Personalizar por instancia

Útil para cambiar el idioma completo o ajustar textos globales:

```go
v := schemavalidator.New(
	schemavalidator.WithMessages(map[string]string{
		"required":          "This field is required.",
		"string_min_length": "Must be at least {min} characters.",
		"int_min":           "Must be >= {min}.",
	}),
)
```

## Personalizar por campo

```json
{
  "usuario": {
    "type": "string",
    "rules": { "required": true, "min_length": 4 },
    "messages": {
      "required": "Ingresa un nombre de usuario.",
      "string_min_length": "Usa al menos {min} caracteres."
    }
  }
}
```

## Placeholders disponibles

| Placeholder | Se reemplaza por |
| :--- | :--- |
| `{min}` | `min_length` (en reglas de longitud) o `min` (en reglas numéricas) |
| `{max}` | `max_length` (en reglas de longitud) o `max` (en reglas numéricas) |
| `{values}` | Lista de `enum` o `set` separada por comas |
| `{param}` | `item_type` o nombre del parámetro en errores de esquema |
| `{types}` | Lista de tipos en `type_mismatch` |

## Códigos de validación de datos

| Código | Mensaje por defecto |
| :--- | :--- |
| `required` | Este campo es obligatorio. |
| `max_depth` | Se excedió la profundidad máxima de anidamiento (`{max}`). |
| `object` | Debe ser un objeto JSON válido. |
| `string` | Debe ser una cadena de texto. |
| `string_min_length` | Debe tener al menos `{min}` caracteres. |
| `string_max_length` | Debe tener como máximo `{max}` caracteres. |
| `string_enum` | Debe ser uno de los siguientes valores: `{values}`. |
| `string_pattern` | El formato no es válido. |
| `uuid` | Debe ser un UUID válido. |
| `int` / `int_min` / `int_max` / `int_enum` | Entero, mínimo `{min}`, máximo `{max}`, lista `{values}`. |
| `float` / `float_min` / `float_max` / `float_enum` | Decimal, mínimo `{min}`, máximo `{max}`, lista `{values}`. |
| `number` / `number_min` / `number_max` / `number_enum` | Número, mínimo `{min}`, máximo `{max}`, lista `{values}`. |
| `bool` | Debe ser un valor booleano. |
| `array` | Debe ser un arreglo. |
| `array_item_type` | Todos los elementos deben ser de tipo `{param}`. |
| `array_min_length` | Debe contener al menos `{min}` elementos. |
| `array_max_length` | Debe contener como máximo `{max}` elementos. |
| `array_set` | Contiene un valor no permitido (permitidos: `{values}`). |
| `array_unique` | No debe contener elementos duplicados. |
| `type_mismatch` | Debe ser de tipo: `{types}`. |

## Códigos de compilación de esquema (`Compile`)

También puedes traducir los errores devueltos por `v.Compile(...)` usando `WithMessages`:

`schema_invalid`, `schema_empty`, `schema_max_depth`, `schema_field_empty`, `schema_field_object`, `schema_type_required`, `schema_type_invalid`, `schema_type_unknown`, `schema_type_only_null`, `schema_rules_object`, `schema_messages_map`, `schema_sub_requires_object`, `schema_sub_empty`, `schema_item_requires_array`, `schema_item_requires_object_type`, `schema_array_limit`, `schema_rule_bool`, `schema_rule_array`, `schema_rule_pattern`, `schema_rule_nonneg_int`, `schema_rule_number`, `schema_rule_range`.

---

Siguiente: [5. Tipos personalizados y límites →](05-tipos-personalizados-y-limites.md)
