# SchemaValidator para Go

Librería liviana sin dependencias externas que valida datos contra un esquema declarativo.

Responde una sola pregunta: **«¿estos datos cumplen con la estructura que espero?»** — y devuelve si son válidos, los errores por campo y **solamente los datos que declaraste en el esquema**.

## Instalación

Requiere **Go 1.22+**.

```bash
go get github.com/dancasdev/schema-validator-go
```

## Inicio rápido

```go
package main

import (
	"fmt"

	schemavalidator "github.com/dancasdev/schema-validator-go"
)

func main() {
	// 1. Crea el validador y compila el esquema una sola vez (seguro para concurrencia).
	v := schemavalidator.New()
	schema := v.MustCompile(`{
		"nombre": {"type": "string", "rules": {"required": true, "min_length": 2}},
		"edad":   {"type": "int",    "rules": {"required": true, "min": 18, "max": 99}},
		"rol":    {"type": "string", "rules": {"enum": ["admin", "user"]}, "default": "user"}
	}`)

	// 2. Valida los datos entrantes (JSON o map[string]any).
	res := schema.Validate(`{"nombre": "Ana", "edad": 25, "extra": "ignorado"}`)

	// 3. Lee el resultado.
	if !res.IsValid() {
		fmt.Println("Errores:", res.Errors())
		return
	}

	fmt.Println(res.Data()) // map[edad:25 nombre:Ana rol:user]
}
```

> El campo `extra` se descartó automáticamente y `rol` tomó su valor por defecto.

## Leer el resultado (`*Result`)

| Método | Qué devuelve |
| :--- | :--- |
| `res.IsValid()` | `true` si no hay errores |
| `res.Errors()` | `map[string]string` con todos los errores (`"ruta": "mensaje"`) |
| `res.Error("edad")` | Mensaje de un campo específico, o `""` si no tiene error |
| `res.HasError("edad")` | `true` si ese campo falló |
| `res.Data()` | `map[string]any` con solo los campos declarados y válidos |
| `res.Get("items.0.sku")` | Valor anidado por ruta con puntos y `bool` indicando si existe |
| `res.ToMap()` | `{"valid": bool, "errors": map, "data": map}` |

## Guía progresiva

Pensada para leerse en orden, de lo esencial a lo avanzado:

1. [Conceptos básicos](docs/01-basicos.md) — Estructura de un campo, `Compile` vs `Validate`, datos limpios, `default` y modo estricto (`null` y `""`).
2. [Tipos y reglas](docs/02-tipos-y-reglas.md) — Los 8 tipos integrados y sus reglas.
3. [Anidamiento y tipos múltiples](docs/03-anidamiento-y-multitipo.md) — Objetos con `schema`, arreglos con `item_schema`/`item_type`/`unique` y `type` como lista.
4. [Mensajes y traducciones](docs/04-mensajes.md) — Personalización global o por campo, placeholders y tabla de códigos.
5. [Tipos personalizados y límites](docs/05-tipos-personalizados-y-limites.md) — Cómo agregar tus propios tipos (`WithType`) y configurar límites de protección.
