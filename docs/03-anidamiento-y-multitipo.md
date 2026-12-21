# 3. Anidamiento y tipos múltiples

## Objetos con subesquema (`schema`)

Cuando `type` incluye `"object"`, puedes declarar `schema` para validar cada propiedad interna y descartar las que no estén listadas:

```json
{
  "cliente": {
    "type": "object",
    "rules": { "required": true },
    "schema": {
      "nombre": { "type": "string", "rules": { "required": true } },
      "correo": { "type": "string", "rules": { "pattern": "^[^@]+@[^@]+$" } }
    }
  }
}
```

Los errores usan notación por puntos: `cliente.nombre`, `cliente.correo`. Puedes leer valores validados con `res.Get("cliente.nombre")`.

## Arreglos de objetos (`item_schema`)

Cuando `type` incluye `"array"`, usa `item_schema` para validar cada objeto de la lista. Sigue respetando `min_length`, `max_length` y `unique`:

```json
{
  "items": {
    "type": "array",
    "rules": { "min_length": 1, "unique": true },
    "item_schema": {
      "sku": { "type": "string", "rules": { "required": true } },
      "qty": { "type": "int",    "rules": { "min": 1 }, "default": 1 }
    }
  }
}
```

- Los errores incluyen el índice del elemento: `items.0.sku`, `items.1.qty`.
- Si un elemento no es un objeto, el error se registra en `items.1`.
- Con `unique: true`, dos objetos con los mismos datos en distinto orden de claves (`{"a":1,"b":2}` y `{"b":2,"a":1}`) se detectan como duplicados.

## Tipos múltiples (`type` como lista)

Un campo puede aceptar varios tipos. El validador prueba cada uno en orden y pasa con el primero que cumpla:

```json
{
  "identificador": {
    "type": ["string", "int"],
    "rules": {
      "min_length": 3,
      "min": 10
    }
  }
}
```

| Valor | Resultado |
| :--- | :--- |
| `"abc"` | ✅ válido (`string`, cumple `min_length: 3`) |
| `42` | ✅ válido (`int`, cumple `min: 10`) |
| `"ab"` | ❌ falla `string_min_length` (muestra `3`) |
| `5` | ❌ falla `int_min` (muestra `10`) |
| `true` | ❌ falla `type_mismatch` (`Debe ser de tipo: string, int.`) |

## Permitir `null`

Añade `"null"` (o `"NULL"`) a la lista de tipos. También funciona combinado con `schema` o `item_schema`:

```json
{
  "meta": {
    "type": ["object", "null"],
    "schema": {
      "origen": { "type": "string", "rules": { "required": true } }
    }
  }
}
```

| Valor | Resultado |
| :--- | :--- |
| `{"origen": "web"}` | ✅ válido |
| `null` | ✅ válido (`Data()["meta"] == nil`) |
| `{}` | ❌ inválido (`meta.origen` es obligatorio) |
| `"texto"` | ❌ inválido |

---

Siguiente: [4. Mensajes y traducciones →](04-mensajes.md)
