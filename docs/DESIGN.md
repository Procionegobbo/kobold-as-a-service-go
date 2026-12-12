# Note di design (per chi viene da Laravel)

Il servizio fa una cosa sola, quindi l'architettura esagonale qui è più didattica che necessaria. Proprio per questo è un buon esempio: si vede lo scheletro senza rumore intorno.

## La struttura

```
cmd/kaas/main.go                  composition root: crea gli adapter e li collega
internal/core/domain/             Kobold, Language, errori di dominio
internal/core/ports/              le interfacce (porte)
internal/core/service/            il caso d'uso "genera un kobold"
internal/adapters/httpapi/        adapter in ingresso: HTTP, throttle, bypass
internal/adapters/polygen/        adapter in uscita: motore Polygen + grammatiche
internal/adapters/ratelimit/      adapter in uscita: rate limiter in memoria
internal/config/                  lettura delle variabili d'ambiente
```

La regola è una: **le dipendenze puntano verso il core**. `domain` non importa niente del progetto, `service` importa solo `domain` e `ports`, gli adapter importano il core ma il core non sa che esistono. Solo `main.go` conosce tutto, ed è l'unico posto dove si sceglie "Polygen" o "rate limiter in memoria".

In Laravel il ruolo di `main.go` lo fa il service container: `bind(KoboldGenerator::class, PolygenGenerator::class)` in un service provider. In Go non c'è container né autowiring: si chiamano i costruttori a mano e si passano gli oggetti. Sembra più verboso, ma tutto il wiring sta in 30 righe leggibili dall'alto in basso, e se manca una dipendenza non compila invece di esplodere a runtime.

Tutto sta sotto `internal/`: Go impedisce ad altri moduli di importare quei package. È un servizio, non una libreria, quindi non c'è API pubblica da mantenere.

## Le porte

`ports.go` dichiara tre interfacce:

- `KoboldService` (porta in ingresso): quello che il mondo esterno può chiedere al core. L'handler HTTP dipende da questa interfaccia, non dalla struct concreta, così i test dell'handler possono passare un servizio finto che restituisce errori a comando.
- `KoboldGenerator` (porta in uscita): "qualcosa che inventa kobold". Oggi è Polygen; domani potrebbe essere un LLM o un file di kobold precotti, e il core non cambierebbe.
- `RateLimiter` (porta in uscita): oggi in memoria; con più repliche dietro un load balancer servirebbe un adapter Redis, che implementa la stessa interfaccia.

Una differenza importante rispetto a PHP: in Go le interfacce sono **implicite**. `polygen.Generator` non scrive da nessuna parte `implements KoboldGenerator`; basta che abbia i metodi giusti. La riga `var _ ports.KoboldGenerator = (*Generator)(nil)` è un trucco idiomatico per farsi dire dal compilatore, subito, se l'implementazione smette di rispettare la porta.

Il throttle è un tema da "bordo HTTP", non logica di business, quindi il middleware sta nell'adapter HTTP. Il limiter però è dietro una porta perché è uno stato esterno (contatori) che si vuole poter sostituire.

## Dove sta il JSON

Le grammatiche producono JSON. Si potrebbe mettere i tag `json:"KoboldName"` direttamente su `domain.Kobold` e chiudere lì, ma così il dominio dipenderebbe da due formati esterni insieme: l'output delle grammatiche e la risposta HTTP. Invece:

- l'adapter Polygen ha la sua struct `sheet` che sa leggere l'output delle grammatiche;
- l'adapter HTTP ha `koboldResponse` che definisce il contratto pubblico;
- `domain.Kobold` è una struct pulita in mezzo.

Oggi le due struct hanno le stesse chiavi (per compatibilità con la versione Laravel) e sembra una duplicazione. Il giorno che si vuole cambiare la risposta API (per esempio chiavi in snake_case) senza toccare le grammatiche, si tocca un file solo. È lo stesso motivo per cui in Laravel si usano le API Resource invece di restituire il model.

Nella struct `sheet` i campi sono `*string`: un puntatore nil significa "chiave mancante", una stringa vuota significa "presente ma vuota". Serve perché il cognome può legittimamente essere vuoto, mentre una chiave mancante è un bug della grammatica.

## Errori

Il dominio dichiara errori "sentinella" (`ErrInvalidLanguage`, `ErrGrammarUnavailable`, `ErrMalformedOutput`). Gli adapter li avvolgono con `fmt.Errorf("%w: ...", domain.ErrX, dettaglio)`: il `%w` mantiene l'errore originale nella catena, e chi sta sopra controlla con `errors.Is(err, domain.ErrX)`. È l'equivalente Go delle eccezioni tipizzate più `catch (GrammarException $e)`, ma esplicito: ogni funzione restituisce l'errore e chi chiama decide.

L'handler HTTP è l'unico posto che traduce errori in status code (422, 500). Il dettaglio tecnico finisce nel log, al client va un messaggio generico.

## Validazione della lingua

Due livelli, come nell'originale:

- `domain.ParseLanguage` dice se il codice è **ben formato** (due lettere). È una regola del dominio, non dell'HTTP: se domani arriva una CLI, vale lo stesso.
- Il **fallback** su `it` per lingue sconosciute sta nel service, perché dipende da cosa sa fare il generatore (`Supports`). Il dominio non sa quali grammatiche esistono.

## Polygen: grammatiche e concorrenza

Le grammatiche sono incluse nel binario con `//go:embed`. Il deploy è un singolo file, senza cartelle da copiare accanto. L'adapter accetta però un qualsiasi `fs.FS`: in produzione quello embedded, nei test un `fstest.MapFS` in memoria con grammatiche minuscole, e con `KAAS_GRAMMAR_DIR` una cartella vera per provare grammatiche nuove senza ricompilare.

Le grammatiche vengono parsate **una volta all'avvio**: se una è rotta il servizio non parte, invece di fallire alla prima richiesta. In PHP ogni richiesta riparte da zero e si riparsava tutto ogni volta; un processo Go invece vive a lungo e conviene fare il lavoro pesante una volta sola.

Il server HTTP di Go gestisce ogni richiesta in una goroutine, quindi tutto ciò che è condiviso deve essere sicuro in concorrenza. `polygen.Grammar` è immutabile e si può condividere; `polygen.Generator` no (ha stato interno). Per questo ogni richiesta crea un generatore nuovo: costa pochissimo ed evita qualsiasi lock. `go test -race` verifica che non ci siano accessi concorrenti sbagliati.

## Rate limit

Un token bucket per IP, con `golang.org/x/time/rate` (il pacchetto "semi-standard" del team Go). Due dettagli:

- `Allow` usa `ReserveN` e poi `CancelAt` invece del semplice `Allow()`: così una richiesta rifiutata sa anche quanto aspettare, e lo comunica con `Retry-After`. E le richieste rifiutate non consumano token: un client che martella non resta bloccato per sempre.
- La mappa IP → bucket crescerebbe all'infinito; una goroutine la ripulisce ogni minuto dai bucket inattivi da 10 minuti. Il mutex protegge la mappa; i singoli `rate.Limiter` sono già thread-safe per conto loro.

L'IP viene da `RemoteAddr`. Dietro un reverse proxy tutti avrebbero l'IP del proxy, quindi con `KAAS_TRUST_PROXY=true` si usa l'**ultimo** valore di `X-Forwarded-For`, quello aggiunto dal nostro proxy. I valori prima li può scrivere il client come vuole: usare il primo permetterebbe a chiunque di cambiare IP a ogni richiesta e aggirare il limite.

## Bypass

Stesso design dell'originale: header `X-Bypass-Key` confrontato con le chiavi in `THROTTLE_BYPASSERS`. Una differenza voluta: il confronto è a **tempo costante** (`crypto/subtle`) sugli hash SHA-256 delle chiavi, e scorre sempre tutte le chiavi. Con `in_array` o `==` il confronto si ferma al primo byte diverso, e in teoria misurando i tempi di risposta si può indovinare un segreto un byte alla volta. Hashare prima rende le stringhe della stessa lunghezza, così non trapela nemmeno quella. Costa nulla, quindi tanto vale.

Una richiesta con chiave valida non tocca proprio il limiter, quindi non consuma i token del suo IP.

## Homepage

La homepage è solo un'altra faccia dell'adapter HTTP: un handler che chiede al core (porta `KoboldService`) un kobold per lingua e lo mette in un template. Il core non sa che esiste una pagina HTML, esattamente come non sa che esiste il JSON.

- **`html/template`** è il Blade di Go, con una differenza importante: l'escaping è *contestuale*. Sa se sta scrivendo dentro un attributo, un URL, uno `<script>` o del testo, e applica l'escaping giusto per ciascuno. Il JSON di esempio finisce nella pagina già sicuro, senza `{!! !!}` né `e()`.
- Il template è parsato **una volta**, all'avvio, con `template.Must`: un errore di sintassi fa fallire subito il programma e tutti i test, invece di dare 500 alla prima visita. Il rendering avviene in un buffer e solo dopo si scrive la risposta, così un errore a metà diventa un 500 pulito e non mezza pagina con status 200.
- Niente Tailwind né Vite: un CSS scritto a mano con la stessa palette, incluso con `go:embed` insieme al template e al JS delle tab. Il deploy resta un solo binario. Il dark mode usa `prefers-color-scheme`.
- I campioni sono in una piccola **cache di 15 secondi** (come il `Cache::remember` dell'originale), protetta da un mutex. Il lock viene tenuto anche durante la generazione: dura microsecondi, e così quando la cache scade una sola richiesta rigenera mentre le altre aspettano, invece di generare tutte insieme (il cosiddetto *cache stampede*).
- La homepage **non è throttlata**: grazie alla cache, mille visite costano al massimo due generazioni ogni 15 secondi.
- Il pattern `GET /{$}` serve solo `/`. Un pattern `/` nudo nel `ServeMux` di Go prende *tutto* ciò che non corrisponde ad altro, quindi ogni URL sbagliato avrebbe mostrato la homepage invece di un 404.
- Gli esempi di codice puntano a `https://kaas.procionegobbo.it`, dove gira il servizio: chi legge la pagina live deve poter copiare il curl e funzionare. `KAAS_PUBLIC_URL` cambia l'URL (per uno staging), e con `auto` usa l'host della richiesta, comodo in locale per provare gli esempi contro `localhost`.

## Config

Variabili d'ambiente lette una volta all'avvio in una struct `Config`. `config.Load` riceve la funzione di lookup (`os.Getenv` in produzione, una mappa nei test): è dependency injection anche questa, in piccolo, e evita di sporcare l'ambiente del processo nei test.

## Test

- dominio e service: test puri con un generatore finto scritto a mano (in Go non serve una libreria di mock: un tipo con i metodi giusti soddisfa l'interfaccia);
- adapter Polygen: 500 generazioni per lingua sulle grammatiche vere, più casi d'errore con grammatiche finte;
- rate limiter: orologio finto, niente `time.Sleep`;
- HTTP: `httptest` sul router vero con il core e le grammatiche vere, l'equivalente dei feature test di Laravel.
