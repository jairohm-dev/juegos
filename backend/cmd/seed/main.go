package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"juegoimpostor.local/backend/internal/config"
)

type catSeed struct {
	slug  string
	name  string
	image string
	subs  []subSeed
}

type subSeed struct {
	slug  string
	name  string
	words []wordSeed
}

// wordSeed — palabra con sus pistas. El game service elige aleatoriamente 2-3
// de las hints al iniciar la ronda y se las muestra al impostor.
//
// REGLA DE ORO PARA LAS HINTS:
//   - Una palabra (o dos como máximo). Nunca una frase descriptiva.
//   - Deben sugerir el ÁMBITO de la palabra, no describirla.
//     Ejemplo BIEN para "Sandía": "Verano", "Verde", "Refrescante"
//     Ejemplo MAL para "Sandía": "Es muy grande y verde por fuera"
//   - El impostor debe poder sonar coherente sin adivinar la palabra exacta.
//   - Es OK que un hint sea ambiguo entre varias palabras de la categoría:
//     eso es lo que hace que el juego sea interesante.
type wordSeed struct {
	text  string
	hints []string
}

var data = []catSeed{
	{
		slug: "animales", name: "Animales",
		image: "/imgs/categories/animales.svg",
		subs: []subSeed{
			{"mamiferos", "Mamíferos", []wordSeed{
				{"León",     []string{"Salvaje", "Rugido", "Sabana", "Felino", "Realeza"}},
				{"Tigre",    []string{"Salvaje", "Asia", "Sigilo", "Felino", "Rayas"}},
				{"Elefante", []string{"Grande", "Memoria", "Manada", "África", "Mamífero"}},
				{"Jirafa",   []string{"Altura", "Sabana", "Manchas", "Hierba", "Cuello"}},
				{"Caballo",  []string{"Galope", "Granja", "Crines", "Carrera", "Establo"}},
				{"Vaca",     []string{"Granja", "Leche", "Pastizal", "Rumiante", "Establo"}},
				{"Perro",    []string{"Mascota", "Lealtad", "Ladrido", "Cola", "Hogar"}},
				{"Gato",     []string{"Mascota", "Sigilo", "Maullido", "Ronroneo", "Hogar"}},
				{"Lobo",     []string{"Bosque", "Manada", "Aullido", "Cazador", "Salvaje"}},
				{"Oso",      []string{"Bosque", "Fuerza", "Hibernación", "Salvaje", "Pelaje"}},
			}},
			{"aves", "Aves", []wordSeed{
				{"Águila",   []string{"Cielo", "Cazador", "Vista", "Símbolo", "Vuelo"}},
				{"Búho",     []string{"Noche", "Sabiduría", "Silencio", "Misterio", "Bosque"}},
				{"Loro",     []string{"Selva", "Colores", "Voz", "Tropical", "Pico"}},
				{"Pingüino", []string{"Frío", "Hielo", "Nadador", "Esmoquin", "Polar"}},
				{"Pavo",     []string{"Plumas", "Granja", "Banquete", "Cola", "Ave"}},
				{"Gallina",  []string{"Granja", "Huevo", "Cacareo", "Plumas", "Corral"}},
				{"Canario",  []string{"Amarillo", "Canto", "Pequeño", "Jaula", "Trino"}},
				{"Tucán",    []string{"Selva", "Pico", "Tropical", "Colores", "Amazonas"}},
			}},
			{"marinos", "Marinos", []wordSeed{
				{"Tiburón",  []string{"Mar", "Diente", "Aleta", "Cazador", "Profundidad"}},
				{"Delfín",   []string{"Mar", "Inteligente", "Salto", "Sonrisa", "Manada"}},
				{"Ballena",  []string{"Mar", "Gigante", "Canto", "Profundidad", "Mamífero"}},
				{"Pulpo",    []string{"Mar", "Tentáculo", "Tinta", "Camuflaje", "Inteligencia"}},
				{"Cangrejo", []string{"Mar", "Pinza", "Playa", "Caparazón", "Arena"}},
				{"Estrella de mar", []string{"Mar", "Cinco", "Arena", "Lento", "Fondo"}},
			}},
		},
	},
	{
		slug: "comida", name: "Comida",
		image: "/imgs/categories/comida.svg",
		subs: []subSeed{
			{"frutas", "Frutas", []wordSeed{
				{"Manzana", []string{"Árbol", "Crujiente", "Otoño", "Salud", "Fruta"}},
				{"Plátano", []string{"Tropical", "Amarillo", "Cáscara", "Mono", "Racimo"}},
				{"Naranja", []string{"Cítrico", "Jugo", "Vitamina", "Desayuno", "Árbol"}},
				{"Sandía",  []string{"Verano", "Refrescante", "Picnic", "Jugosa", "Sed"}},
				{"Piña",    []string{"Tropical", "Corona", "Hawái", "Ácida", "Postre"}},
				{"Uva",     []string{"Vino", "Racimo", "Otoño", "Viñedo", "Año nuevo"}},
				{"Fresa",   []string{"Postre", "Crema", "Roja", "Primavera", "Mermelada"}},
				{"Mango",   []string{"Tropical", "Dulce", "Verano", "India", "Pulpa"}},
			}},
			{"platos-peruanos", "Platos peruanos", []wordSeed{
				{"Ceviche",        []string{"Limón", "Pescado", "Costa", "Fresco", "Bandera"}},
				{"Lomo saltado",   []string{"Wok", "Fusión", "Salteado", "Criollo", "Arroz"}},
				{"Aji de gallina", []string{"Amarillo", "Cremoso", "Picante", "Arroz", "Pollo"}},
				{"Causa",          []string{"Frío", "Capas", "Amarillo", "Limeño", "Papa"}},
				{"Anticucho",      []string{"Parrilla", "Brocheta", "Callejero", "Carbón", "Noche"}},
				{"Tacu tacu",      []string{"Frejol", "Costra", "Criollo", "Sobras", "Limeño"}},
			}},
		},
	},
	{
		slug: "deportes", name: "Deportes",
		image: "/imgs/categories/deportes.svg",
		subs: []subSeed{
			{"equipos", "Equipos", []wordSeed{
				{"Fútbol",  []string{"Pelota", "Cancha", "Pasión", "Mundial", "Equipo"}},
				{"Básquet", []string{"Aro", "Salto", "Cancha", "EE.UU.", "Pelota"}},
				{"Vóley",   []string{"Red", "Saque", "Cancha", "Equipo", "Salto"}},
				{"Hockey",  []string{"Palo", "Disco", "Canadá", "Hielo", "Equipo"}},
				{"Rugby",   []string{"Ovalada", "Británico", "Fuerza", "Equipo", "Choque"}},
			}},
			{"individuales", "Individuales", []wordSeed{
				{"Tenis",     []string{"Raqueta", "Red", "Cancha", "Wimbledon", "Individual"}},
				{"Boxeo",     []string{"Ring", "Guantes", "Puños", "Rounds", "Combate"}},
				{"Atletismo", []string{"Pista", "Olimpiadas", "Carrera", "Maratón", "Velocidad"}},
				{"Natación",  []string{"Piscina", "Estilos", "Brazada", "Olímpico", "Tiempo"}},
				{"Surf",      []string{"Ola", "Tabla", "Costa", "Verano", "Equilibrio"}},
				{"Esgrima",   []string{"Espada", "Máscara", "Duelo", "Olímpico", "Estocada"}},
			}},
		},
	},
	{
		slug: "lugares", name: "Lugares",
		image: "/imgs/categories/lugares.svg",
		subs: []subSeed{
			{"paises", "Países", []wordSeed{
				{"Perú",      []string{"Andes", "Inca", "Pacífico", "Gastronomía", "Sudamérica"}},
				{"Argentina", []string{"Tango", "Asado", "Pampa", "Sudamérica", "Fútbol"}},
				{"México",    []string{"Tacos", "Mariachi", "Norteamérica", "Pirámides", "Desierto"}},
				{"Brasil",    []string{"Carnaval", "Amazonas", "Portugués", "Samba", "Playa"}},
				{"Japón",     []string{"Sushi", "Asia", "Anime", "Tradición", "Isla"}},
				{"Italia",    []string{"Pasta", "Roma", "Europa", "Arte", "Bota"}},
				{"Egipto",    []string{"Pirámide", "Nilo", "Faraón", "Desierto", "África"}},
			}},
			{"ciudades", "Ciudades", []wordSeed{
				{"Lima",          []string{"Costa", "Capital", "Gastronomía", "Pacífico", "Colonial"}},
				{"Cusco",         []string{"Andes", "Inca", "Piedra", "Turismo", "Altura"}},
				{"Tokio",         []string{"Metrópolis", "Japón", "Neón", "Tecnología", "Tradición"}},
				{"París",         []string{"Romance", "Torre", "Arte", "Europa", "Moda"}},
				{"Buenos Aires",  []string{"Porteño", "Tango", "Obelisco", "Argentina", "Avenida"}},
				{"Nueva York",    []string{"Rascacielos", "Libertad", "Metrópolis", "Broadway", "Manhattan"}},
			}},
		},
	},
}

func main() {
	cfg, err := config.Load("")
	if err != nil {
		fail("config: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, cfg.Postgres.DSN())
	if err != nil {
		fail("connect: %v", err)
	}
	defer conn.Close(ctx)

	for i, c := range data {
		var catID string
		err := conn.QueryRow(ctx,
			`INSERT INTO categories (slug, name, image_url, sort_order)
			 VALUES ($1,$2,$3,$4)
			 ON CONFLICT (slug) DO UPDATE
			   SET name = EXCLUDED.name,
			       image_url = EXCLUDED.image_url
			 RETURNING id`,
			c.slug, c.name, c.image, i,
		).Scan(&catID)
		if err != nil {
			fail("category %s: %v", c.slug, err)
		}
		for j, s := range c.subs {
			var subID string
			err := conn.QueryRow(ctx,
				`INSERT INTO subcategories (category_id, slug, name, sort_order)
				 VALUES ($1,$2,$3,$4)
				 ON CONFLICT (category_id, slug) DO UPDATE SET name = EXCLUDED.name
				 RETURNING id`,
				catID, s.slug, s.name, j,
			).Scan(&subID)
			if err != nil {
				fail("subcategory %s: %v", s.slug, err)
			}
			for _, w := range s.words {
				wl := normLetters(w.text)
				var wordID string
				err := conn.QueryRow(ctx,
					`INSERT INTO words (subcategory_id, text, first_letter, letter_count)
					 VALUES ($1,$2,$3,$4)
					 ON CONFLICT (subcategory_id, text) DO UPDATE SET text = EXCLUDED.text
					 RETURNING id`,
					subID, w.text, firstLetter(w.text), wl,
				).Scan(&wordID)
				if err != nil {
					fail("word %q: %v", w.text, err)
				}
				// Hints: borramos las que ya estaban para esta palabra antes
				// de insertar el set nuevo. Así, si actualicé el seed con
				// hints distintas, la BD refleja la nueva versión sin
				// acumular legacy de runs anteriores.
				if _, err := conn.Exec(ctx,
					`DELETE FROM word_hints WHERE word_id = $1`, wordID); err != nil {
					fail("clear hints for %q: %v", w.text, err)
				}
				for k, h := range w.hints {
					if _, err := conn.Exec(ctx,
						`INSERT INTO word_hints (word_id, text, sort_order)
						 VALUES ($1,$2,$3)`,
						wordID, h, k,
					); err != nil {
						fail("hint %q for %q: %v", h, w.text, err)
					}
				}
			}
		}
	}
	fmt.Println("seed done")
}

func firstLetter(s string) string {
	r := []rune(strings.ToUpper(strings.TrimSpace(s)))
	if len(r) == 0 {
		return ""
	}
	return string(r[0])
}

func normLetters(s string) int {
	c := 0
	for _, r := range s {
		if r != ' ' && r != '-' {
			c++
		}
	}
	return c
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
