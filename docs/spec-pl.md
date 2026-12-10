> Oryginał specyfikacji (po polsku). Tłumaczenie angielskie: [`spec-en.md`](spec-en.md) (English); przy zmianach aktualizuj oba pliki.
> Inne dokumenty: [README](../README.md) · [podręcznik użytkownika](manual.md) (po angielsku) · [lista zmian](../CHANGELOG.md)

# PageZero — IDE dla Commodore 64

Wersja końcowa 1.0 · 2026-12-03 · źródło: https://claude.ai/artifact/J7DMJwhGFSnUG8QSkEPUJT

PageZero to samodzielne IDE pod C64 (od 1.2 także VIC-20, Plus/4, C128, Commander X16 i MEGA65 jako kolejne cele): jeden natywny plik wykonywalny, start poniżej 300 ms, a w środku wszystko od BASIC V2 po C, grafikę, SID i debugger na VICE. Specyfikacja bazuje na tym, co już działa w pluginie C64 Studio (c64\_asm) dla Untitled 3000, i opisuje docelowy produkt bez edytora-gospodarza. To wersja końcowa 1.0: wszystkie decyzje są zamknięte poza jednym punktem na końcu dokumentu (sprawdzenie nazwy).

## Nazwa i założenia

**PageZero** — page zero (zero page) to najszybsza pamięć 6502: 256 bajtów, adresowanie o cykl krótsze. Nazwa mówi to, co ma robić IDE: mało miejsca, dużo prędkości, blisko sprzętu. Hasło: *„Everything for the C64. Nothing else.”*

Alternatywy na wypadek kolizji nazwy: **Breadbox** (przydomek C64), **VICinity** (VIC-II + sąsiedztwo), **Jiffy** (1/60 s zegara KERNAL; uwaga na znak JiffyDOS).

Twarde budżety lekkości (mierzone w CI na każdym commicie, regres = czerwony build):

| Miara | Budżet |
| --- | --- |
| Zimny start do edytowalnego okna | < 300 ms |
| RAM bez projektu / z projektem 50 plików | < 75 MB / < 120 MB |
| Rozmiar instalki (bez VICE i kompilatorów) | < 40 MB |
| Opóźnienie klawisz → piksel | < 8 ms (1 klatka 120 Hz) |
| Otwarcie pliku 1 MB (wygenerowane dane) | < 100 ms, pełne kolorowanie |
| CPU w bezczynności | 0 % (brak pętli renderowania bez zdarzeń) |

Zasady projektowe:

- **Jeden natywny binarny plik**, bez Electrona, bez przeglądarki, bez Pythona w runtime. macOS, Windows, Linux.
- **Offline zawsze**: help, mapa pamięci, opkody, dokumentacja KERNAL wbudowane.
- **Wszystko wbudowane, co da się zrobić dobrze samemu**: tokenizer BASIC, asembler 6502, konwertery grafiki, obrazy dysków. Zewnętrzne narzędzia (VICE, cc65, KickAssembler, Prog8, oscar64) tylko tam, gdzie pisanie własnych nie ma sensu.
- **Programy zewnętrzne tylko z ustawień użytkownika**, nigdy z pliku projektu (reguła z C64 Studio: projekt nie wybiera programu, argumentów ani miejsca zapisu).
- **Ciężka praca poza wątkiem UI**, debounce z kontrolą nieaktualnego widoku, limity rozmiaru wszędzie.
- **Bez telemetrii.** Bez kont. Bez aktualizacji w tle bez zgody.
- **Angielski jako język bazowy, z lokalizacją**: interfejs, komunikaty, help, dokumentacja, nazwy komend i ustawień po angielsku. Tłumaczenia w plikach TOML (go-i18n), wkompilowane w plik wykonywalny przez `embed`. Polska lokalizacja w zestawie od pierwszego wydania. Język z systemu, z ręcznym wyborem w ustawieniach. Identyfikatory komend i kluczy ustawień nie są tłumaczone, więc skróty i pliki konfiguracji działają w każdym języku. CI wykrywa brakujące i nieużywane klucze tłumaczeń.

## Architektura

Wszystko, co PageZero robi sam, działa w jednym procesie; VICE, kompilatory i clangd to osobne procesy za wąską granicą (TCP, stdio), więc ich zawieszenie kończy się komunikatem, nie zamknięciem IDE.

_Diagram architektury: w dokumencie źródłowym (link wyżej). Jeden proces PageZero (UI: edytor, grafika, debugger, SID; rdzeń: projekt i build, języki, zpasm i BASIC, debug info) ↔ osobne procesy: VICE (monitor binarny TCP 127.0.0.1), kompilatory, clangd (LSP), Ultimate 64 (HTTP w LAN)._

Moduły rdzenia to osobne pakiety Go (`internal/m6502`, `internal/lang/…`, `internal/gfx`, `internal/vice`, `internal/debuginfo`, `internal/sid`), testowane bez GUI; UI tylko je wywołuje.

## Stos technologiczny

Go + Gio. Go jest autorowi bliższy, kompiluje się w sekundy i daje jeden plik wykonywalny na Windows, Linux i macOS. Rust wygrywa tylko w dwóch miejscach (dojrzalsze GUI, brak GC przy dźwięku) i żaden z tych minusów nie jest duży, więc wybieramy Go.

| Kryterium | Go | Rust | Wynik |
| --- | --- | --- | --- |
| Znajomość języka | bliższy autorowi | słabsza | Go (najważniejsze przy dużym projekcie jednej osoby) |
| GUI | Gio v0.10: immediate mode, GPU, Windows/macOS/Linux, IME, aktywnie rozwijane | egui: więcej gotowych widgetów i użytkowników | Rust lekko; edytor kodu i tak piszemy sami w obu |
| Dźwięk SID na żywo | GC z krótkimi pauzami: bufor audio 20–40 ms zamiast kilku ms | brak GC | Rust lekko; przy buforze bez różnicy dla IDE |
| Biblioteki C/C++ (reSIDfp) | cgo | crate `cc` | remis: oba potrzebują kompilatora C++ na każdej platformie |
| Czas kompilacji | sekundy | minuty przy dużym projekcie | Go |
| Współbieżność (VICE, buildy, LSP) | gorutyny i kanały | async lub wątki | Go lekko |
| Bezpieczny regex | `regexp` (RE2, liniowy) w bibliotece standardowej | crate `regex` | remis |

| Warstwa | Wybór | Uwagi |
| --- | --- | --- |
| Język | Go (aktualna stabilna wersja, przypięta w `go.mod`) | jeden moduł, pakiety w `internal/` |
| GUI | Gio (`gioui.org`): Direct3D 11 na Windows, Metal na macOS, Vulkan/OpenGL na Linux | rysowanie tylko na zdarzenie; Windows bez cgo, macOS i Linux z cgo |
| Bufor tekstu | własny piece table + własny widget edytora | wbudowany `widget.Editor` Gio jest za słaby na IDE |
| Kolorowanie | ręczne leksery przyrostowe per język (jak w C64 Studio) | bez tree-sitter, żeby nie dokładać cgo; semantykę C daje clangd |
| C: semantyka | klient LSP do clangd (opcjonalny) | completion i błędy bez własnego frontendu C |
| Audio | miniaudio (jeden plik C, domena publiczna / MIT-0) przez cgo, ring buforu w C | decyzja 2026-12-04; ta sama warstwa C++ co reSIDfp, więc Windows też buduje się z cgo (MinGW-w64 w Dockerze); systemowe biblioteki audio ładowane w czasie działania |
| SID | reSIDfp przez cgo, za cienkim interfejsem C | najwierniejsza emulacja 6581/8580 |
| VICE | proces zewnętrzny, monitor binarny po TCP 127.0.0.1 | sprawdzone w C64 Studio |
| Konfiguracja | TOML: użytkownika + projektu | projekt bez prawa wyboru programów |
| Lokalizacja | go-i18n, pliki TOML per język w `embed.FS` | patrz zasada o języku |
| Skrypty użytkownika | gopher-lua (czysty Go, Lua 5.1, piaskownica) | bez cgo; zrobione w 1.2 (zob. Pomoc i narzędzia) |
| Testy | `go test`, pliki golden, testy UI Gio renderowane bez okna, testy z prawdziwymi narzędziami pomijane bez narzędzi | ta sama dyscyplina co w pluginie |

**Trzy platformy to wymóg, nie cel.** Wszystko kompiluje się i działa na Windows, Linux i macOS (amd64 i arm64):

- CI buduje i testuje każdy commit na natywnych runnerach trzech systemów (bez krzyżowej kompilacji cgo); czerwony system blokuje merge.
- Funkcja, która nie działa na którymś systemie, nie wchodzi do wydania.
- Ścieżki tylko przez `path/filepath`, CRLF, nazwy plików bez rozróżniania wielkości liter na Windows i macOS, `x64sc.exe` na Windows.
- Paczki: `.zip` i instalator na Windows, podpisany i notaryzowany `.dmg` na macOS, AppImage, `.tar.gz` i `.deb` na Linux.

Procesy: IDE (UI + rdzeń, praca w gorutynach), VICE (osobny proces), opcjonalnie clangd. Awaria VICE ani clangd nie kładzie IDE.

## Edytor tekstu

Jeden rdzeń edytora obsługuje każdy język; języki dokładają tylko lekser, analizę i akcje. Bez limitu 8 slotów podświetleń z Untitled 3000: dekoracje są własne i nieograniczone.

- **Podstawy**: wiele kursorów, zaznaczenie kolumnowe, nieograniczone undo z grupowaniem, szukaj/zamień z regex (bezpieczny silnik: `regexp` z Go, RE2, liniowy), zwijanie bloków, minimapa, miękkie zawijanie wierszy (przełącznik na zakładkę, domyślnie włączony dla plików tekstowych; długie wiersze kodu przewijają się w bok), podział widoku 2×2, zakładki, sesja przywracana po restarcie.
- **Rynna (gutter)** z kolumnami: numer linii, cykle 6502 (`4`, `4+`, `2+`), bajty, adres z listingu, breakpoint (kropka; romb gdy warunek), znacznik zmian względem gita.
- **Inlay hints**: adres pod etykietą, rozmiar bloku danych, nazwa koloru przy `poke 53280,`, wartość stałej, krótka nazwa zmiennej BASIC (`score` → `SC`).
- **Hover** jak w C64 Studio: opkod z wszystkimi trybami adresowania i flagami, liczba w hex/dec/bin z mapą pamięci C64, słowo kluczowe BASIC z tokenem, kod sterujący PETSCII.
- **Nawigacja**: idź do definicji (F12), referencje (Shift+F12), symbole pliku i projektu (Ctrl+T), idź do adresu (`$c000` → linia źródła), idź do linii BASIC.
- **Completion**: instrukcje, dyrektywy wybranego asemblera, etykiety projektu, słowa kluczowe i kody sterujące BASIC (`{` w stringu), rejestry I/O po nazwie (`VIC_BORDER`).
- **Diagnostyka na żywo** (squiggle, F8, panel Problems): błędy kompilatora + własne sprawdzenia (np. BASIC: GOTO w próżnię, zmienne kolidujące na 2 literach, słowo kluczowe w nazwie).
- **Font i znaki**: wbudowany font w stylu C64 (własny, nie z ROM) jako opcja; PETSCII graficzne w stringach pokazywane jako glify, wpisywane przez paletę lub skróty CBM/Shift.
- **Formatowanie**: auto-wcięcia, wyrównanie kolumn asemblera (etykieta / instrukcja / operand / komentarz), formatter strukturalnego BASIC.
- **Automatyczne numery linii BASIC** (BASIC V2 i dialekty; `[editor] auto_number`, domyślnie włączone; `auto_number_step`, domyślnie 10, od 1 do 1000; `Edit > Auto Line Numbers (BASIC)`): Enter na końcu ponumerowanej linii zaczyna następną linię kolejnym numerem i spacją; gdy ten numer dosięgałby następnej linii, bierze się środek luki, a gdy nie ma miejsca, nie wstawia się numeru (najwyższy to 63999). Enter w linii zawierającej tylko numer usuwa ten numer. Enter w środku linii dzieli ją jak zwykle. Numer należy do tego samego kroku cofania co Enter; tryb wstawiania Vim, `o` i `O` robią to samo.
- **Paleta komend** (Ctrl+Shift+P) i w pełni przemapowywalne skróty; preset klawiszy VS Code / JetBrains.

### Okno IDE

Powłoka okna jest rysowana przez Gio, więc wygląda i działa tak samo na trzech systemach.

- **Eksplorator projektu**: drzewo folderu projektu na lewym pasku (przełączane Ctrl+B), z przeciąganym separatorem. Foldery najpierw, nazwy bez rozróżniania wielkości liter, zawartość folderu wczytywana dopiero przy rozwinięciu (start nie przegląda całego drzewa). Foldery ukryte i wyjściowe (`.git`, katalog `build`) wyszarzone lub pominięte. Strzałki, Enter, Left/Right; menu kontekstne: nowy plik, nowy folder, zmiana nazwy, usunięcie (do kosza systemowego, a gdy się nie da, po potwierdzeniu), pokaż w Finderze/Eksploratorze. Odświeżanie przy odzyskaniu fokusu i po buildzie, bez odpytywania w pętli. Ścieżki nigdy nie wychodzą poza folder projektu.
- **Pasek menu** w oknie, rysowany przez Gio na Windows i Linuksie: Plik, Edycja, Zaznaczenie, Widok, Idź, Budowanie, Debugowanie, Narzędzia, Pomoc. Każda pozycja to komenda z rejestru komend, ze skrótem z aktywnej mapy klawiszy; pozycje niedostępne są wyszarzone. Obsługa myszą i klawiaturą (Alt lub F10, strzałki, Enter, Esc). Na macOS te same menu są w systemowym pasku menu (NSMenu), ze standardowym menu aplikacji (O programie, Ustawienia, Ukryj, Zakończ) i menu Okno; skróty są tam tylko pokazane, a obsługuje je mapa klawiszy okna; zamknięcie programu (także Zakończ w Docku i wylogowanie) pyta o niezapisane pliki.
- **Zamknięcie okna** (przycisk zamknięcia, menu paska tytułu, Alt+F4) pyta o niezapisane pliki jak Plik > Zakończ i Cmd+Q: Zapisz, Nie zapisuj, Anuluj; Anuluj zostawia okno otwarte. Po odpowiedzi okno zamyka się zwykłą drogą (zapis sesji, zatrzymanie VICE) i program kończy działanie, także na macOS. Zdarzenie zamknięcia w Gio da się odrzucić we wszystkich czterech backendach (macOS, Windows, X11, Wayland).
- **Upuszczanie z menedżera plików** (Finder, Eksplorator, menedżer plików Linuksa) na okno: `.sid` trafia do biblioteki muzyki projektu (jak Muzyka > Dodaj utwór); plik tekstowy lub źródłowy otwiera się w karcie według zasad Plik > Otwórz (limit rozmiaru, obraz dysku, `.prg` lub plik grafiki we własnym widoku, pliki spoza projektu dozwolone); folder otwiera się jako projekt, po pytaniu o niezapisane pliki, jak Plik > Otwórz folder; PNG, JPEG lub GIF otwiera import obrazu z tym plikiem; wszystko inne jest wymienione na pasku stanu. Kilka plików otwiera się po kolei; jedno upuszczenie otwiera tylko jeden folder (pierwszy; pasek stanu mówi, że resztę pominięto) i importuje tylko jeden obraz.
- **Natywne okna wyboru** pliku i folderu (Otwórz plik, Otwórz folder, Zapisz jako); ostatnio otwarte pliki i foldery w podmenu Plik.
- **Zamknij folder** (`file.closeFolder`; menu Plik, paleta poleceń i menu kontekstowe tylko korzenia eksploratora; bez domyślnego skrótu; wyłączone, gdy nie ma otwartego folderu): zamyka folder tak, jak otwarcie innego go zastępuje (najpierw pytanie o niezapisane pliki, Anuluj przerywa; karty, projekt i usługi projektu zatrzymane) i zostawia stan jak przy pierwszym uruchomieniu bez folderu. Sesja nie przywraca folderu przy następnym starcie; zostaje on w Ostatnich. Nic nie jest usuwane z dysku.
- **Zakładki**: po jednej na dokument (z zachowaną historią undo), ze znacznikiem zmian, przyciskiem zamknięcia, zamykaniem środkowym przyciskiem myszy, Ctrl+Tab i Ctrl+Shift+Tab, zamykaniem z pytaniem o zapis. Edytory grafiki są zakładkami jak pliki.
- **Podział 2×2**: do czterech grup, każda z własnymi zakładkami; ten sam dokument może być w dwóch grupach (wspólny bufor, osobny widok i kursor).
- **Paleta komend** (Ctrl+Shift+P): wyszukiwanie rozmyte po wszystkich komendach ze skrótami; Ctrl+P otwiera plik projektu po nazwie (indeks budowany leniwie, poza wątkiem UI).
- **Sesja** (otwarte zakładki, aktywna, podział, szerokość i widoczność paska, rozwinięte foldery) zapisywana w katalogu konfiguracji użytkownika i przywracana po starcie; brakujące pliki są pomijane.
- **Mapy klawiszy**: domyślnie VS Code, preset JetBrains, własne zmiany w pliku `keymap.toml` obok ustawień.

### Tryb Vim

Domyślnie edytor działa jak współczesne IDE (skróty w stylu VS Code). Tryb Vim to opcja dla tych, którzy wolą pracować w Vimie: włączana jednym ustawieniem albo `:set vim`, pełnoprawna, a nie zestaw paru skrótów.

- **Tryby**: normal, insert, replace, visual, visual line, visual block, command line, operator-pending. Tryb widoczny w pasku statusu i kształtem kursora.
- **Ruchy i obiekty tekstowe**: `w b e W B E`, `f t F T ; ,`, `%`, `gg G`, `{ }`, `H M L`, `*` `#`, `iw aw i" a( it`…, liczniki (`3dw`), operatory `d c y > < = g~ gu gU`, powtarzanie `.`.
- **Rejestry, makra, znaczniki**: rejestry nazwane i numerowane, `"+` jako schowek systemowy, makra `q`/`@`, znaczniki `m`/`'`, skoki `Ctrl-O` / `Ctrl-I`.
- **Wyszukiwanie i zamiana**: `/` `?` `n N`, `:s` i `:%s` z flagami `g c i`, `:g` / `:v`. Silnik regex liniowy, jak w zwykłym szukaniu.
- **Komendy ex mapowane na IDE**: `:w :q :e :sp :vs :bn`, a także `:build`, `:run`, `:debug`, `:renumber`, `:dis $c000` itp. Każda komenda z palety jest dostępna jako `:nazwa`.
- **Obiekty specyficzne dla C64**: `il` / `al` (linia BASIC z numerem), `ib` (blok danych `!byte`), `]l` / `[l` (następna/poprzednia etykieta), `gd` (definicja), `K` (help słowa pod kursorem), `Ctrl-A` / `Ctrl-X` na liczbach `$hex` i `%bin`.
- **Konfiguracja**: `~/.config/pagezero/vim.toml` z `map` / `noremap` / `set` i klawiszem leader. Opcjonalnie import podzbioru `.vimrc` (tylko mapowania i opcje, bez Vimscript).
- **Klawisze na Windows i Linuksie**: Vim zajmuje Ctrl+litera; Ctrl+Shift+litera uruchamia komendę IDE z Ctrl+litera, a tam gdzie ten klawisz jest zajęty (Znajdź, Eksplorator, Idź do pliku, Idź do linii ...) robi to Alt+litera, a gdy Alt+litera ma własną komendę, Alt+Shift+litera (Cofnij jest na Alt+Shift+Z, bo Alt+Z to Zawijaj wiersze). `ide_keys = ["ctrl+p"]` w `vim.toml` oddaje wybrane klawisze Ctrl do IDE. Menu pokazują klawisz, który działa. macOS używa Cmd i nic się nie zmienia. Idź do linii to także `:N` / `NG`.
- **Współpraca z resztą IDE**: wiele kursorów z trybu visual block, relatywne numery linii obok kolumny cykli, `hjkl` w edytorach grafiki i w widoku pamięci (opcjonalnie).
- **Własna implementacja**, bez Neovima jako procesu w tle: zachowuje budżety lekkości i reaguje bez opóźnień. Zgodność sprawdzana zestawem testów klawisz → stan bufora.

## Języki i kompilatory

Każdy język ma ten sam poziom wsparcia: kolorowanie, diagnostyka, build jednym klawiszem, debugowanie na poziomie źródła i podgląd 6502. Narzędzia wbudowane działają bez instalowania czegokolwiek.

| Język | Pliki | Toolchain | Wbudowane | Debug na poziomie źródła |
| --- | --- | --- | --- | --- |
| BASIC V2 | `.bas` (tekst petcat) | własny tokenizer (jak `petcat -w2` poza miejscami, w których ROM C64 działa inaczej: skrót bierze pierwsze słowo tablicy ROM, więc `pO` to POKE, a `?` to PRINT; sprawdzone w VICE), detokenizer, renumber | tak | linie BASIC, zmienne, błędy (`?SYNTAX ERROR`) |
| Strukturalny BASIC | `.sbas` | własny kompilator → numerowany BASIC V2 | tak | linia źródła ↔ linia BASIC, długie nazwy ↔ 2-literowe |
| Simons' BASIC, TSB (Tuned Simons' BASIC) | `.sbs`, `.tsb` lub dyrektywa `#dialect` | własny tokenizer z tabelą tokenów dialektu ($64 xx dla Simons') | tak | jak BASIC V2 + słowa dialektu w helpie |
| BASIC 3.5 / 7.0 (słowa) | dyrektywa `#dialect` (`basic35`, `basic7`) | domyślny BASIC projektu Plus/4 lub C128; poza nim składnia do przenoszenia kodu C16/C128: własny tokenizer z tabelą maszyny (3.5: $80-$FD; 7.0 także dwubajtowe $CE i $FE), adres ładowania $1001 / $1C01; uruchamiany w `xplus4` / `x128`, nigdy na C64 | tak | tak, w projekcie swojej maszyny |
| Asembler 6502 | `.asm`, `.s`, `.a`, `.tas` | wbudowany **zpasm** (składnia ACME i 64tass), zewnętrzne: ACME, 64tass, KickAssembler, ca65/ld65, DASM | zpasm | linie, etykiety, makra rozwinięte w podglądzie |
| C | `.c`, `.h` | cc65 (C89+), llvm-mos (C99/C23, C++), oscar64 (C99, mocne optymalizacje pod C64) | nie | linie, globalne; lokalne tam, gdzie kompilator daje DWARF/dbg |
| Prog8 | `.p8` | prog8c (Java) → 64tass | nie | linie Prog8 przez listing 64tass |
| Logo (Commodore 64 Logo) | `.lgo`, `.logo` | brak: język gościnny (`internal/guest`), którego interpreterem jest Language Disk z `images.logo` (własny `.d64` użytkownika, podłączony tylko do odczytu jako stacja 8; `-drive9type 1541 -9` dla dysku z buildu); build zapisuje `.d64` ze źródłami jako plikami PRG `NAZWA.LOGO` w formacie własnego SAVE Logo (`$00 $20`, potem wielkie litery PETSCII, `$0D` na linię); Uruchom wpisuje `LOAD"LOGO",8` i `RUN`, czeka na baner `welcome to logo`, potem `SETDISK 9`, `READ "NAZWA` i linię startową; sprawdzone na prawdziwym Language Disk | tak (buduje dysk) | nie: błędy widać tylko na ekranie C64 |
| Forth (durexForth) | `.fs`, `.fth`, `.4th` | brak: język, którego interpreter działa wewnątrz emulatora (wzorzec `internal/guest`); build zapisuje `.d64` ze źródłami jako plikami PRG w PETSCII (adres ładowania, potem tekst, linie kończą się `$0D`), Uruchom startuje VICE z `.crt` durexForth z `images.durexforth` i dyskiem w napędzie 8, czeka na baner na ekranie i wpisuje `include <main>` (lub wygenerowany plik `pzstart` ze słowem startowym) | tak (buduje dysk) | nie: błędy widać tylko na ekranie C64 |
| COMAL 80 | `.cml` | brak: język, którego interpreter działa wewnątrz emulatora (wzorzec `internal/guest`); źródła pisze się bez numerów linii, a build je numeruje (10, 20, ...; źródło z numerami zostaje bez zmian), zapisuje pliki SEQ z tekstem ASCII na `.d64`, Run uruchamia VICE z kartridżem COMAL 80 z `images.comal80` (tylko wskazanie własnej kopii, komercyjny) i dyskiem w napędzie 8, czeka na baner i wpisuje `enter "main"` oraz `run` | tak (buduje dysk) | nie: błędy widać tylko na ekranie C64 |
| Pascal (Oxford Pascal, Pascal 64) | `.pas` | brak: Oxford Pascal to język gościnny (`internal/guest`): dysk dostarczony przez użytkownika (`images.oxford_pascal`, tylko wskazanie, komercyjny) w napędzie 8, dysk z buildu w napędzie 9; Run wpisuje `LOAD"*",8`, `RUN`, czeka na komunikat startowy i wpisuje źródło do jego edytora liniowego (pierwsza linia z numerem, pusta linia, `r`); niesprawdzone na prawdziwym dysku. Pascal 64 (`dialect = "pascal64"`) tylko w edytorze: jego kompilator działa przez pytania i wymianę dysków, Build zgłasza testy i że nie ma czego uruchomić | Oxford: tak (buduje dysk) | nie |
| Turbo Rascal | `.ras`, `.tru` | wiersz poleceń TRSE (`trse -cli`), tylko wywoływany, w zaufanym folderze | nie | tylko etykiety (TRSE zapisuje plik `.sym`, bez linii źródła); Run działa |
| Dane | `.bin`, `.prg`, `.koa`, `.spd`, `.ctm`, `.sid` | edytory wbudowane | tak | podgląd w pamięci VICE |

Wybór kompilatora: z ustawień użytkownika albo wykrycie po treści pliku (jak w C64 Studio: `!to` → ACME, `.cpu` → 64tass, `BasicUpstart2` → KickAssembler, `.s` z dyrektywami ca65 → ca65). KickAssembler może uruchamiać wtyczki Javy wskazane w źródle, więc build KickAssemblerem rusza tylko w zaufanym folderze: gdzie indziej PageZero pyta, czy zaufać folderowi i zbudować, czy anulować. Pozostałe asemblery i kompilatory nie uruchamiają kodu projektu i budują w każdym folderze. Sprawdzanie cc65 przy zapisie też działa tylko w zaufanym folderze.

**zpasm** — własny asembler, bo daje to, czego zewnętrzne nie dają: przyrostowa asemblacja przy każdym naciśnięciu klawisza (adresy i cykle w rynnie bez buildu), dokładna mapa adres ↔ linia dla debuggera, rozwinięcia makr widoczne w edytorze, nielegalne opkody, wyjście `.prg`, `.bin`, etykiety VICE i plik debug. Zgodność potwierdzana testami: te same źródła przez ACME/64tass i zpasm dają identyczne bajty.

**Strukturalny BASIC** (rozszerzenie tego z C64 Studio): etykiety zamiast numerów, wcięcia, `if … then … else … end if`, `do … loop until`, `while … wend`, `for` z blokiem, `repeat … until`, `select case`, `sub name(…)` → `GOSUB` z przekazywaniem przez zmienne, `proc` / `function` z własnymi parametrami i zmiennymi `local` (funkcje w wyrażeniach, rekurencja przez programowy stos), `const`, długie nazwy mapowane na unikalne 2-literowe, `include`, `asm … end asm` (wstawka maszynowa z SYS), `data` z etykietą i `restore label` (emulowane przez wskaźnik DATA). Wynik to zwykły numerowany BASIC V2, który można wkleić na prawdziwe C64.

**Asystent BASIC** (BASIC V2, dialekty i strukturalny BASIC przez skompilowany listing): podczas pisania sprawdza program i każde znalezisko podaje z przetłumaczonym komunikatem, jednym zdaniem „dlaczego” i — gdzie się da — szybką poprawką (Ctrl/Cmd+. „Quick Fix” albo żarówka na marginesie; poprawka to jeden krok cofania). Reguły: kolizje nazw zmiennych (liczą się 2 pierwsze znaki i przyrostek; poprawka: zmiana nazwy), słowo kluczowe w nazwie, NEXT bez FOR, NEXT nie do swojej pętli, ponad 10 zagnieżdżonych FOR, rekurencja GOSUB, RETURN bez GOSUB, wpadanie do podprogramu (poprawka: wstaw END), linie nieosiągalne, indeks tablicy > 10 bez DIM (poprawka: dodaj DIM), DIM dwa razy, DIM po użyciu, FN bez DEF FN, skoki do nieistniejących linii (poprawki: najbliższa linia, utwórz linię), stałe poza zakresem (POKE/PEEK/SYS/WAIT/CHR$), tekst > 255 znaków, przepełnienie, zakres liczb całkowitych, dzielenie przez stałe zero, liczba READ wobec DATA, niezgodność typów. Analiza jest liniowa i ograniczona; gdy czegoś nie da się rozstrzygnąć statycznie, komunikat mówi „może”. Te same znaleziska trafiają do panelu Problemy po buildzie jako ostrzeżenia lub informacje (nigdy nie blokują buildu) i nie dublują się z warstwą na żywo. W panelu są pogrupowane (nazwy, wartości, tablice, funkcje, pętle, DATA, przebieg programu, uruchomienie), a wybranie jednego pokazuje w panelu pomocy wyjaśnienie, poprawki, pomoc F1 słowa kluczowego i dokumentację komórki pamięci, której dotyczy.

**Błędy wykonania z VICE**: każde zwykłe uruchomienie programu BASIC jest obserwowane przez monitor VICE (tylko 127.0.0.1): punkt kontrolny na obsłudze błędu interpretera ($A437; $E38B dla dialektów) i na END/STOP odczytuje numer błędu, bieżącą linię ($39/$3A) i — z limitami — zmienne. Program bez przerwy dochodzi do READY albo, jeśli tak ustawiono (`[debug] basic_error_stop`), zatrzymuje się. Błąd pokazujemy przy linii źródła: czerwone podkreślenie, przetłumaczone wyjaśnienie (np. „?BAD SUBSCRIPT ERROR IN 120: tablica A ma 11 elementów (od 0 do 10), a indeks wynosił 15”), wartości zmiennych z tej linii, proponowana poprawka jako szybka poprawka oraz „…, potem uruchom ponownie” jednym kliknięciem. BREAK i END są informacjami. Obserwacja nie spowalnia programu: punkty kontrolne trafiają tylko przy błędzie i na końcu.

**Asystent kodu maszynowego** (asembler: ACME, KickAssembler, ca65, DASM, 64tass i zpasm; C: oscar64, llvm-mos, cc65): to samo prowadzenie co dla BASIC-a (komunikaty, zdanie „dlaczego”, szybkie poprawki, grupy w panelu Problemy, panel pomocy) dla asemblera i C. Kontrole asemblera, liniowe i ograniczone: skok warunkowy poza zasięgiem (poprawka: odwróć skok i dodaj `jmp`), pomyłki strona zerowa/absolutny (wskaźnik na $FF, `jmp ($xxFF)`, operand absolutny dla adresu strony zerowej), natychmiastowa wartość 16-bitowa (poprawka: `#<` albo `#>`), brak `#`, zapisy do rejestrów tylko do odczytu, do nieużywanych adresów I/O i do ROM, podprogram wołany przez `jsr` bez `rts` (poprawka: dodaj `rts`), niezrównoważony stos, duplikaty i niezdefiniowane etykiety (poprawka: najbliższa nazwa), kod nieosiągalny, procedury przerwań, które nie zachowują rejestrów, nie potwierdzają $D019 ani $DC0D (poprawka: `asl $d019`) albo kończą się `rts` zamiast `rti`, kod samomodyfikujący, który celuje w adres tylko do odczytu lub nie-kod, segmenty nad BASIC-iem, I/O i KERNAL-em oraz nieudokumentowane rozkazy, gdy tryb asemblera ich nie przyjmuje (poprawka: dyrektywa CPU). Kontrole C: wskaźnik na $D000-$DFFF bez `volatile` (poprawka: dodaj), duże lokalne tablice (poprawka: `static`) i liczniki pętli `int`, które mogłyby być `unsigned char` (informacja). Cel asemblera jest sprawdzany jako całość: nazwy definiowane w pozostałych plikach (także włączanych) i dyrektywa CPU w którymkolwiek z nich liczą się dla każdego pliku, więc niezdefiniowane etykiety i nieudokumentowane rozkazy są zgłaszane w pliku, który ich używa; cel z nieznalezionym include jest sprawdzany tylko po tekście samego pliku. Build wypisuje te same znaleziska jako ostrzeżenia lub informacje (nigdy nie blokują), raz wraz z tymi na żywo.

**Błędy wykonania programów w kodzie maszynowym**: każde zwykłe uruchomienie programu w asemblerze lub C (`.prg`, bez loadera, nie debug) jest obserwowane przez monitor VICE (tylko 127.0.0.1; VICE startuje z `-jamaction 2`). Obserwacja zgłasza rozkaz JAM/KIL, nieoczekiwane BRK, przepełnienie i niedopełnienie stosu, skok lub JSR do pamięci, której program nie załadował (RAM poniżej $A000 i $C000-$CFFF), RTS lub RTI pod taki adres oraz wykonanie w przestrzeni I/O. Każdy błąd jest pokazany w linii źródła, którą dają informacje debugowe dla licznika programu (przy skoku w nicość: w linii rozkazu, który skoczył, z historii CPU VICE, a w razie braku w linii wywołania), z przyczyną, rejestrami, flagami i szczytem stosu, poprawką tam, gdzie istnieje (np. brakujące `rts`), oraz „popraw i uruchom ponownie”. Zdarzenia są zgłaszane raz na miejsce, najwyżej 16 na uruchomienie. Zdarzenie stosu jest pokazywane przy rozkazie, który odłożył lub zdjął bajt.

## Podgląd 6502

Każdy plik źródłowy ma obok panel **6502**: kod maszynowy, który z niego powstaje, z cyklami, bajtami i synchronizowanym podświetleniem linii w obie strony. To uogólnienie panelu 6502 Code z C64 Studio na wszystkie języki.

| Źródło | Co pokazuje panel | Skąd |
| --- | --- | --- |
| C | asembler wygenerowany przez kompilator, linia C ↔ blok instrukcji, etykiety lokalne, długie skoki | cc65 `-S` + plik dbg; llvm-mos `-S` + DWARF; oscar64 `-g` listing |
| Prog8 | wygenerowany kod 64tass z liniami `.p8` | wyjście prog8c |
| Turbo Rascal | brak (TRSE zapisuje `.asm` obok źródła; bez mapy linii) | wyjście TRSE |
| Asembler | po rozwinięciu makr, pętli `!for` i warunków; adresy końcowe | zpasm (na żywo) |
| Strukturalny BASIC | wygenerowany numerowany BASIC V2 (już jest w C64 Studio) | kompilator `.sbas` |
| BASIC V2 / dialekty | bajty tokenów linii (`$99` PRINT …), wskaźniki linków, rozmiar programu | tokenizer |
| BASIC → 6502 (podgląd kompilacji) | czytelny asembler z kompilatora BASIC, linia BASIC ↔ blok, wywołania procedur ROM | MOSpeed (zewnętrzny, Java); własny zpbc później, jeśli MOSpeed nie wystarczy |

Wspólne funkcje panelu:

- suma cykli i bajtów zaznaczenia (`Σ 13–16 cykli · 9 B`), także zaznaczenia w źródle wysokiego poziomu;
- **budżet rastra**: zaznacz pętlę, podaj liczbę przebiegów, panel pokazuje linie rastra (63 cykle PAL, 65 NTSC, minus badlines);
- diff między dwiema wersjami lub dwoma kompilatorami (cc65 vs oscar64 vs llvm-mos: rozmiar i cykle funkcji obok siebie);
- kompilacja na żywo z debounce, tylko gdy panel jest widoczny, tylko w zaufanym folderze lub na żądanie. Wbudowani dostawcy (zpasm, BASIC) zawsze kompilują na żywo; ci, którzy uruchamiają kompilator (C, Prog8), robią to przy edycji i zapisie tylko w folderze, któremu użytkownik zaufał, a poza nim tylko po naciśnięciu Odśwież. Zaufane foldery to lista w własnych ustawieniach użytkownika (`[trust] folders`), ustawiana poleceniem Plik > Zaufaj folderowi projektu po potwierdzeniu; zaufanie obejmuje folder ze wszystkim pod nim, a plik projektu nigdy nie może sam sobie zaufać;
- kliknięcie instrukcji ustawia breakpoint na jej adresie;
- wskazanie wiersza podświetla jego linię źródła w edytorze, a kliknięcie wiersza przenosi tam kursor; wiersz instrukcji ma podpowiedź z cyklami i bajtami, a dla wywołania biblioteki uruchomieniowej cc65 (`jsr pushax`, `jmp incsp2` ...) także nazwę i opis procedury;
- dla C poziom optymalizacji (default, none, size, speed) można zmienić w panelu; startuje od `optimize` celu, każda karta pamięta własny wybór i nigdy nie zmienia projektu.

**Testy gier z nagranym wejściem** (Build > Nagraj test gry, Zakończ nagrywanie, Dodaj asercję ekranu; odtwarzane przez Uruchom testy 6502): sesja gry (stany joysticka i wpisane klawisze według numeru klatki) jest nagrywana w VICE do `tests/NAZWA.gametest.toml` i odtwarzana deterministycznie (reset zasilania, klatki liczone od monitora BASIC, program wstrzyknięty do RAM) z asercjami na pamięć, tekst ekranu, rejestry i PC w podanych klatkach; błędy pokazują klatkę i różnicę w panelu Problemów. Joystick jest zapisywany przez CIA 1 (monitor nie ma na to polecenia). Tylko C64. Zob. `docs/game-tests.md`.

**Testy jednostkowe 6502** (Build > Uruchom testy 6502, Ctrl+Shift+T, Cmd+U na Macu), bez VICE:

- test to jedna linia komentarza obok procedury, dla każdego asemblera (`;` lub `//`): `; @test "dodaje" call add16 a=$10 mem[$fb]=$01,$02 expect a=$30 c=0 mem[$fd]=$03 cycles<=40`. Wartości startowe: rejestry `a x y sp p`, flagi `c z i d v n`, `mem[adres]=bajty`; sprawdzenia to samo plus `cycles` (`= <= >= < >`); `limit=N` zmienia limit cykli (domyślnie 1 000 000). Adresy i wartości mogą być etykietami z `+`/`-` oraz `<`/`>`;
- program pochodzi z wbudowanego asemblera (razem z niezapisanymi buforami); dla asemblera, którego on nie czyta (KickAssembler, ca65, DASM), z ostatniego buildu: PRG i etykiety z jego pliku etykiet, listingu lub pliku debug;
- każdy test działa na rdzeniu 6502 IDE (wszystkie 256 opkodów, co do cyklu) w świeżej pamięci 64 KB: ustawia się rejestry i pamięć, procedura jest wywoływana z adresem powrotu na stosie i działa do swojego RTS; potem porównuje się rejestry, flagi, pamięć i cykle;
- nieskończona pętla zatrzymuje się na limicie cykli; BRK, opkod JAM i skok w pamięć, której program nie wypełnia, to błędy z adresem;
- BASIC i KERNAL tylko z VICE użytkownika, przygotowane jak po resecie i przełączane przez `$01`; bez nich test, który wywołuje obszar ROM, jest zgłaszany jako „wymaga ROM-ów” (ostrzeżenie, nie porażka). Bez VIC, CIA, SID i przerwań: I/O to zwykła pamięć, liczy się tylko linia rastra;
- wyniki to wiersze panelu Problems (zaliczony: info; niezaliczony: błąd z wartością oczekiwaną i rzeczywistą oraz cyklami; wymaga ROM-ów: ostrzeżenie); kliknięcie przenosi do linii testu. Dyrektywy czyta liniowy skaner, z limitami długości linii, liczby testów (1000), bajtów na element (256) i limitu cykli.

## Grafika

Jeden silnik rysowania obsługuje każdy tryb VIC-II z jego prawdziwymi ograniczeniami kolorów: edytor nie pozwoli narysować czegoś, czego C64 nie wyświetli, i pokazuje konflikty kolorów w komórce na czerwono.

| Tryb / zasób | Rozdzielczość i kolory | Formaty wejścia/wyjścia |
| --- | --- | --- |
| Tekst standardowy (PETSCII) | 40×25 znaków, kolor na znak, tło globalne | `.petmate`, `.c`, `.bin`, źródło asm/C/BASIC DATA |
| Tekst multicolor | 4×8 podwójnych pikseli, 3 globalne + 1 na znak (kolor znaku 8–15 włącza MC, daje kolor 0–7) | jw. |
| ECM (extended background) | 64 znaki, 4 kolory tła | jw. |
| Bitmapa hires | 320×200, 2 kolory na komórkę 8×8 | Art Studio `.art`/`.hpi`, `.bin`, PNG |
| Bitmapa multicolor | 160×200, 3 kolory na komórkę + tło | Koala `.koa` (10003 B), Advanced Art Studio `.ocp`, PNG |
| FLI / AFLI | kolor ekranu zmieniany co linię | `.fli`, `.afl` + gotowy displayer |
| IFLI / NUFLI (interlace) | podgląd z miganiem 50 Hz i uśrednionym kolorem | `.ifl`, `.nuf` + displayer |
| Zestaw znaków | 256 × 8×8, hires/multicolor; `.bin` z N × 8 bajtów (N 1–256) zachowuje rozmiar | `.bin`, `.64c`, źródło (jak w C64 Studio) |
| Kafelki i mapy | kafelki N×M znaków (wzory 1×1 do 4×4, dowolny rozmiar albo brak: zestaw znaków z kolorami), lista kafelków, kopiuj/wklej/duplikuj/odbij/obróć kafelek, liczniki użycia i Optymalizuj, które usuwa nieużywane i powtórzone znaki oraz kafelki (jeden krok cofania, najpierw pytanie, ostrzeżenie powyżej 256 znaków, w ECM 64), import obrazu (PNG, JPEG lub GIF jest konwertowany z paletą, ditheringiem i dopasowaniem z okna importu, cięty na znaki i kafelki rozmiaru projektu, powtórzone zapisane raz, jeden krok cofania, liczniki i ostrzeżenie powyżej 256 znaków), zmiana rozmiaru kafelka (przegrupowanie z usunięciem powtórzeń, odmowa gdy mapa się nie dzieli, jeden krok cofania po pytaniu), edycja znaków na żywo w VICE (tylko zmienione bajty; kolory do RAM kolorów tylko na życzenie), mapa dowolnej wielkości z przewijaniem klawiaturą i ramką ekranu, kolor na kafelek lub znak; historia cofania jest ograniczona do 32 MB | CharPad `.ctm`, `.bin` |
| Sprite'y | 24×21 hires, 12×21 MC, powiększenia X/Y, nakładki hires na MC, animacje | SpritePad `.spd`, `.bin`, źródło |

Narzędzia rysowania: ołówek, linia, prostokąt, elipsa, wypełnienie, zaznaczenie/kopiuj/wklej, przesuń z zawijaniem, odbicia, obroty, zamiana kolorów, warstwy podglądu (siatka znaków, komórek, rastra), undo bez limitu.

Kluczowe funkcje:

- **Import PNG/GIF/JPG z konwersją**: dopasowanie do palety (Pepto, Colodore, VICE), dithering (Floyd–Steinberg, Bayer, brak), wybór trybu docelowego i tła z najmniejszym błędem, podgląd przed/po.
- **Edycja w źródle** (z C64 Studio): zaznaczasz blok `!byte` / tablicę C / `DATA`, edytujesz, zapis wraca w to samo miejsce z zachowaniem dyrektywy, formatu liczb i komentarzy. Do tego `!binary` / `.incbin`: edycja pliku binarnego, do którego źródło się odwołuje.
- **Edycja na żywo w VICE**: przy działającym programie zmiana piksela trafia od razu do pamięci emulatora (binarny monitor, zapis pamięci), bez przebudowy.
- **Animacje sprite'ów**: oś czasu klatek, ping-pong, podgląd z prędkością w klatkach PAL, eksport tabeli wskaźników.
- **Podgląd multipleksera**: sprite'y na ekranie z liczeniem ile wypada na linię rastra (limit 8) i ostrzeżeniem.
- **Ten sam zasób w dwóch grupach**: karta grafiki lub pliku przeciągnięta do drugiej grupy otwiera ten sam zasób z osobnym widokiem (narzędzie, zoom, zaznaczenie) i osobnym wejściem nad wspólnym modelem.
- **Eksport z displayerem**: obrazek + gotowy kod wyświetlający jako `.prg` do uruchomienia jednym klawiszem.
- **ROM tylko z instalacji VICE użytkownika**, nigdy w repo ani w paczce.

## Muzyka i SID

PageZero odtwarza `.sid` natywnie (reSIDfp, 6581 i 8580), wstawia muzykę do programu we właściwe miejsce w pamięci i ma własny edytor efektów dźwiękowych. Pełnego trackera nie piszemy w pierwszych fazach: integrujemy istniejące.

- **Odtwarzacz**: PSID/RSID, wybór subtune, PAL/NTSC, model SID, wyciszanie głosów, oscyloskop na głos, podgląd rejestrów `$D400`–`$D418` na żywo, pętla fragmentu.
- **Info o pliku**: adres ładowania, init, play, zajęte strony pamięci, prędkość (VBI/CIA), autor i tytuł. Ostrzeżenie, gdy muzyka nachodzi na kod, grafikę lub bank VIC projektu.
- **Przeglądarka HVSC**: lokalna kopia użytkownika (ścieżka w ustawieniach), wyszukiwanie po autorze/tytule, STIL i Songlengths. Nic nie jest pobierane bez zgody.
- **Muzyka w projekcie**: przeciągnij `.sid` do projektu → wpis w mapie pamięci, `!binary`/`.incbin` z pominięciem nagłówka, szablon wywołania init/play w przerwaniu rastra. Relokacja przez sidreloc (zewnętrzny), gdy adres koliduje.
- **Edytor efektów (SFX)**: fala, ADSR, puls z modulacją, filtr, arpeggio i slide na osi ramek; odsłuch od razu; eksport jako dane + mały player w asm/C/BASIC (POKE).
- **Klawiatura SID**: granie nut na klawiaturze komputera do testowania instrumentów i wartości rejestrów.
- **Trackery zewnętrzne**: GoatTracker 2, SID-Wizard, CheeseCutter uruchamiane z pliku projektu; po zapisie automatyczny eksport `.sid`/`.bin` i przebudowa. Programy trackerów są tylko w ustawieniach użytkownika, uruchamiane na jego polecenie; eksport po zapisie rusza sam wyłącznie w zaufanym folderze (gdzie indziej: polecenie ręczne). Zapis wykrywany przy aktywacji okna i po zakończeniu trackera, bez odpytywania.
- **Debug muzyki w VICE**: podgląd rejestrów SID w zatrzymanym programie, czas playera w liniach rastra (profiler).
- **Więcej niż jeden układ SID**: gdy utwory projektu wymieniają w nagłówkach dodatkowe układy albo wymienia je plik projektu (`sid_chips`, tylko adresy), PageZero sam uruchamia VICE z `-sidextra` i `-sid2address`... Najwyżej 3 dodatkowe układy, każdy pod adresem będącym wielokrotnością `$20` od `$D420` do `$D7E0` lub od `$DE00` do `$DFE0` (tylko takie adresy przyjmuje VICE); inne są odrzucane komunikatem i nic się nie uruchamia. Listę edytuje się w panelu Muzyka; nigdy nie jest to program ani opcja.

## VICE i debugger

Debugger działa na źródle każdego języka i rozmawia z VICE przez monitor binarny na 127.0.0.1 (wolny port, tylko lokalnie), tak jak C64 Studio. Prawdziwy C64 przez Ultimate 64 / 1541 Ultimate II+ to drugi cel uruchomienia.

**Uruchamianie**

- F5 debug, Ctrl+F5 uruchom, Shift+F5 stop (na macOS, gdzie system zajmuje Ctrl+F1 do Ctrl+F8, a klawisze F wymagają Fn: Cmd+Shift+R lub F5 debug, Cmd+R uruchom, Cmd+Alt+. lub Shift+F5 stop; na macOS IDE nie używa klawisza Control poza Ctrl+Tab, a menu pokazują klawisze aktywnej mapy); autostart przez wstrzyknięcie do RAM albo z `.d64` (prawdziwe ładowanie z dysku), PAL/NTSC, warp do startu programu.
- **Wygoda VICE**: zamknięcie okna VICE nigdy nie pyta o potwierdzenie (`+confirmonexit`; `[emulator] confirm_on_exit = true` przywraca pytanie VICE); Run używa ponownie VICE, który sam uruchomił, gdy opcje są te same (`reuse = false` wyłącza); pozycja i rozmiar okna są pamiętane między uruchomieniami we własnym pliku PageZero `vice-window.json` (`remember_window = false` wyłącza); Włącz/wyłącz dźwięk VICE wycisza działający VICE przez monitor (`sound = true` to domyślny stan przy starcie); Uruchom program ponownie resetuje maszynę i uruchamia ostatnio zbudowany program bez budowania.
- **Zastosuj zmiany w działającym programie** (Alt+F5; zastąpiło Hot reload, którego identyfikatory poleceń działają dalej jako aliasy): przebudowa i zapis tylko zmienionych bajtów (zakresy odległe o najwyżej 8 bajtów łączone) do działającego programu, przy jednym zatrzymaniu procesora, bez resetu, przy zwykłym uruchomieniu i w debuggerze; breakpointy idą za swoimi wierszami. Odmawia (i proponuje Uruchom program ponownie), gdy build nie jest zwykłym, niespakowanym PRG z kodem maszynowym, układ się przesunął (adres ładowania, rozmiar, segmenty, etykieta wewnątrz programu), PC jest w zmienionym zakresie albo w zmienionej procedurze przerwania (cele wektorów $0314-$0319 i $FFFA/$FFFE) lub zmiana dotyczy danych, do których program pisze (segmenty rw/bss/zp z ld65, bajty zmienione od załadowania; tylko te można wymusić). Zastosuj zmiany i skocz kontynuuje od adresu lub etykiety (reguły PC i przerwań są wtedy pomijane). Niebezpieczna zmiana nigdy sama nie uruchamia programu od nowa. Pasek stanu i panel Problemy mówią, co zapisano; `[run] hot_reload_on_save` stosuje zmiany przy zapisie.
- **Snapshoty**: zapis i przywrócenie stanu VICE jednym klawiszem („wróć do chwili przed błędem”), lista snapshotów w projekcie.
- **Debugowanie wstecz (przewijanie)**: Krok wstecz (jedna instrukcja; w BASIC-u jedna linia), Krok wstecz nad (nad podprogramem lub przerwaniem, które właśnie wróciło), Cofnij do kursora lub breakpointu (ograniczone wyszukiwanie), karta Przewijanie z zapisanymi zatrzymaniami (kliknięcie przenosi do punktu). Snapshot VICE przy każdym zatrzymaniu i co sekundę działania (pliki w prywatnym katalogu tymczasowym, limit `[debug] rewind_memory_mb`, domyślnie 64 MB; PageZero trzyma tylko ich listę); punkty pomiędzy osiągane deterministycznym odtworzeniem od najbliższego wcześniejszego snapshotu, sprawdzanym z zapisanymi rejestrami i cyklem (wejście z zewnątrz, np. klawisze wpisane w VICE, rozjeżdża odtworzenie, co jest zgłaszane i cofane). Tylko sesje debugowania VICE (kod maszynowy i BASIC), nie X16, MEGA65 ani języki gościnne. Projekt: `docs/reverse-debugging.md`.
- **Prawdziwy sprzęt**: wysyłka `.prg` do Ultimate 64 / U2+ przez jego REST API w sieci lokalnej (adres w ustawieniach użytkownika; hasło trafia do pęku kluczy macOS albo Menedżera poświadczeń Windows, a na Linuksie zostaje w pliku ustawień). Test „reset i uruchomienie” potwierdza przez API, że maszyna uruchamia program. Bez debugowania, tylko uruchomienie.

**Zatrzymywanie** (z C64 Studio + nowe)

- Breakpointy na liniach asm, C, Prog8, BASIC i `.sbas`; warunki w gramatyce monitora VICE (`A X Y PC SP`, `RL` linia rastra, `CY`, `@io:` pamięć), licznik ignorowanych trafień, logpointy (wypisz wyrażenie i jedź dalej).
- Watchpointy r/w/x na adresie, zakresie, etykiecie, globalnej C, zmiennej BASIC; wskazanie instrukcji, która zrobiła dostęp, i jej linii źródła.
- Zatrzymanie na: `BRK`, wejściu w IRQ/NMI, linii rastra, błędzie BASIC (`?SYNTAX ERROR`), nielegalnym opkodzie (KIL/JAM).
- Krokowanie: into, over (JSR jako całość), out (do RTS), do kursora, linia BASIC po linii, over/into/out po linii źródła w C i Prog8 (gdy informacje debugowe mają mapę linii; poza tym po instrukcji), krok jednej ramki (do następnego VBlank).

**Podgląd po zatrzymaniu**

- Rejestry i flagi NV-BDIZC (zmienione podświetlone), edycja rejestrów.
- **Stos wywołań** odtworzony z adresów powrotu JSR na stosie, zmapowany na etykiety i funkcje C.
- **Historia wykonania**: ostatnie N instrukcji przed zatrzymaniem (historia CPU monitora VICE) ze źródłem.
- Disassembler od PC z liniami źródła, etykietami i oznaczeniem danych.
- **Pamięć**: hex + PETSCII/screen code, edycja bajtów, zmiany od ostatniego zatrzymania podświetlone, mapa ciepła zapisów (próbkowana z historii CPU; opcjonalnie dokładne liczenie zapisów do małego, wybranego zakresu przez watchpointy VICE), widok w kolorach C64 (pamięć jako bitmapa/znaki/sprite'y — szukanie grafiki w RAM).
- **Rejestry I/O rozpisane na bity**: VIC-II (tryb, bank, scroll, sprite'y), SID (głosy, filtr), CIA 1/2 (timery, porty, bank VIC), `$01` (konfiguracja ROM/RAM).
- **Ekran**: obraz z pamięci w chwili zatrzymania (wszystkie tryby, sprite'y, ramka) — renderer z C64 Studio przeniesiony do Go.
- **Zmienne**: globalne C z typami (gdy kompilator je zapisze), zmienne BASIC (float, `%`, `$`, tablice), wyrażenia watch.

**Pomiar**

- Stoper cykli między zatrzymaniami; „ile cykli/linii rastra zajmuje ta funkcja” jednym kliknięciem (breakpoint na wejściu i RTS).
- **Profiler**: profiler VICE (`prof` monitora tekstowego, VICE 3.8 i nowszy: liczy każdy cykl); w starszym VICE próbkowanie historii CPU. Wynik jako mapa ciepła na źródle i lista najgorętszych funkcji. Zob. `docs/profiler.md`.
- **Pokrycie kodu**: które linie źródła się wykonały, z tego samego profilera VICE (`prof flat` i `prof disass` każdej funkcji, która działała, więc zbiór jest dokładny, nie próbkowany; VICE 3.8 i nowszy, bez zastępstwa). Adresy są mapowane na linie przez informacje debugowe każdego toolchaina; linia jest kodem, chyba że informacje oznaczają ją jako dane, jest BASIC-iem albo jej tekst to dyrektywa danych. Margines: zielony pasek dla linii wykonanych, czerwony dla kodu, który się nie wykonał; procent na plik i łącznie w karcie Pokrycie; `build/coverage.info` w formacie LCOV po zatrzymaniu. Polecenia `Uruchom/Zatrzymaj/Wyczyść pokrycie kodu`, `Widok > Pokaż pokrycie kodu`; bez domyślnego klawisza. Nic nie kosztuje, gdy wyłączone; włączone to profiler, który i tak działa od startu sesji debugowania, a odczyt przy Stop to jedno polecenie monitora na funkcję, która działała.
- **Oś rastra**: dla jednej ramki, które procedury (IRQ, player muzyki, logika) zajmują które linie — wykres 312 linii PAL (263 NTSC), zbudowany z historii CPU monitora binarnego, co do cyklu; czas procedury odtwarzacza muzyki pokazany w liniach rastra.
- **Linie VIC** (tylko sesje VICE C64 i C128; odmowa na VIC-20, Plus/4, X16 i MEGA65): `debug.captureVICFrame` uruchamia program na jedną ramkę z zatrzymującym watchpointem zapisu na $D000-$D3FF i pokazuje dla każdej linii rastra $D011/$D016/$D018/$D020/$D021, włączenie, pozycje i rozciągnięcie w pionie duszków, linie bad, linie przerwania rastra (z $D012) oraz każdy zapis do rejestru z cyklem, linią źródła i procedurą kodu, który go wykonał. Pasek koloruje każdą linię kolorem ramki i tła i oznacza linie z zapisami oraz linie przerwań; kliknięcie otwiera kod, najechanie pokazuje linię, filtr listuje tylko zapisy, a tabelę można skopiować jako tekst. Z limitami: najwyżej 2000 zapisów (twardo 20000) i 20 s, potem wynik jest oznaczony jako przerwany; breakpointy użytkownika są w tym czasie wyłączone, a program potem działa dalej.

**Kod w napędzie**

- Debugowanie kodu działającego w 1541 (część szybkiego loadera w napędzie, wysyłana przez M-W i uruchamiana przez M-E). Znacznikiem jest ustawienie projektu `[debug] drive_code = ["src/drive.asm"]`: całe pliki źródłowe, asemblowane pod adresy napędu przez `!pseudopc $0500 { ... }` (ACME, zpasm) albo `.logical` (64tass). Ich linie są wydzielone z mapy linii komputera; breakpoint na takiej linii jest breakpointem napędu 8. Znacznik w komentarzu (`; pagezero: drive8`) odrzucono: plik albo jest kodem napędu, albo nie, a ustawienie widać w jednym miejscu.
- Wybór celu `debug.switchTarget` (paleta, menu Debug, `[Komputer]` / `[Napęd 8]` w panelu Rejestry): komputer, napęd 8, napęd 9, gdy jest podłączony. Gdy celem jest napęd, panel Rejestry (tylko do odczytu), deasemblacja od PC napędu z liniami kodu napędu, widok pamięci oraz Step / Step Over / Step Out / Continue / Run to cursor działają na procesorze napędu; podpowiedzi i F1 korzystają z dokumentacji pamięci 1541 (VIA 1 i VIA 2 z każdym bitem, kolejka i kody zadań, strona zerowa DOS-u, bufory, ROM DOS-u). Checkpoint napędu, który zatrzymuje, czyni jego napęd celem.
- Breakpointy mają numer urządzenia (zapisywany w sesji); breakpointy napędu są kwadratami na marginesie i mają `[8]` w panelu Breakpointy. Breakpointy na adresie zachowują cel, dla którego je ustawiono.
- VICE: checkpointy w przestrzeni pamięci 8-11 (monitor binarny), rejestry, pamięć i kroki napędu przez monitor tekstowy (`r`, `m 8:...`, `z`, `n`, `ret`, `x` po `device 8:`): monitor binarny przed każdym poleceniem pozwala napędowi dogonić komputer, co przesunęłoby go z miejsca zatrzymania. Krok napędu pozwala całej maszynie działać, aż napęd wykona jeden rozkaz. Wymaga prawdziwej emulacji napędu; gdy jest wyłączona, użytkownik dostaje propozycję włączenia jej na sesję. Odmowa dla BASIC-a, języków gościnnych, X16 i MEGA65.

## Projekt, build, nośniki

Projekt to folder z plikiem `pagezero.toml`; jeden build składa kod we wszystkich językach, grafikę i muzykę w `.prg`, dysk albo cartridge, a **mapa pamięci** pilnuje, żeby nic na siebie nie nachodziło.

- **Plik projektu**: cele (`main.prg`, `game.d64`, `game.crt`), segmenty, kolejność linkowania, profile debug/release. Projekt nie może wskazać programu, jego argumentów ani miejsca zapisu poza folderem — to tylko ustawienia użytkownika.
- **Eksport kafelków (`[[tiles]]`)**: plik CharPad `.ctm` projektu jest eksportowany do surowych części (`_chars`, `_attribs`, `_tiles`, `_map`, `_tilecolours`, `_tiletags`, `.bin`) w układzie z wpisu (`map` = `rows` albo `columns`, `tiles` = `interleaved` albo `planar`; wartości 8-bitowe, 16-bitowe gdy jest ponad 256 elementów) oraz, gdy ustawiono `include`, do wygenerowanego pliku include dla ACME/zpasm, 64tass, KickAssemblera, ca65 lub DASM (etykiety i linie `!binary`/`.binary`/`.import binary`/`.incbin`/`incbin`, stałe z rozmiarami, metodą kolorowania i rozmiarem wartości) albo nagłówka C dla cc65 i oscar64 (`#define` i tablice jako dane, definiowane tam, gdzie zdefiniowano `PREFIX_DATA`). Pola: `file`, `out` (nazwa bazowa), `map`, `tiles`, `include`; wszystkie ścieżki przechodzą przez sprawdzanie ścieżek projektu (względne, bez `..`, bez liter dysków, bez linków na zewnątrz), żaden program nie jest wskazywany. Budowanie zapisuje pliki od nowa we własnym procesie (atomowo, bez zewnętrznego programu), gdy `.ctm` lub plik projektu jest nowszy od nich; błędy wskazują `.ctm`. F4 na `!binary` wygenerowanej części otwiera jej `.ctm` (przez wpis, a bez niego po nazwie pliku). Okno eksportu w edytorze kafelków ustawia opcje i zapisuje wpis.
- **Mapa pamięci (wizualna)**: 64 KB jako pasek z segmentami kodu, danych, grafiki, muzyki, ekranu, zestawów znaków; banki VIC i konfiguracja `$01` (gdzie widać ROM, gdzie RAM pod spodem); kolizje na czerwono; przeciągnięcie segmentu zmienia jego adres w źródle.
- **Build przyrostowy**: graf zależności plików (`include`, `!binary`, `#include`), przebudowa tylko tego, co się zmieniło; błędy wszystkich narzędzi w jednym panelu Problems.
- **Obrazy dysków wbudowane** (bez c1541): `.d64`, `.d71`, `.d81` — tworzenie, edycja katalogu (nazwy z PETSCII, separatory, kolejność), import/eksport plików, podgląd BAM, partycje 1581 i pliki REL; taśmy `.t64` edytowalne (dodawanie, usuwanie, zmiana nazw i kolejności plików PRG) i zapisywane przez cele budowania; `.tap` (standardowy format KERNAL, PAL lub NTSC) zapisywany przez cele budowania, w przeglądarce tylko do odczytu.
- **Cartridge**: `.crt` dla 8K, 16K, Ultimax, Magic Desk, EasyFlash (z bankami, opcjonalne EAPI), Ocean, Dinamic, Fun Play, GMod2; szablony startowe.
- **Pakery i crunchery**: exomizer (sfx z adresem startu), opcjonalnie inne z ustawień; rozmiar przed/po w statusie.
- **Szablony projektów**: gra w BASIC, strukturalny BASIC + wstawki asm, demo asm z IRQ rastra, C (cc65 / oscar64 / llvm-mos), Prog8, durexForth hello, COMAL hello, Pascal hello (potrzebuje własnego dysku Oxford Pascal), Logo: kwadrat i spirala (potrzebuje własnego Language Disk), Turbo Rascal hello (potrzebuje TRSE), intro z muzyką i logo.
- **Inspektor plików**: otwarcie dowolnego `.prg` pokazuje adres ładowania, BASIC-owy SYS, detokenizację lub disassembler; `.d64` otwiera się jak folder.
- **Otwórz .prg jako projekt** (menu Plik, `file.prgToProject`): plik programu staje się edytowalnym projektem, który buduje się z powrotem do tych samych bajtów (`internal/prgimport`). Użytkownik wybiera plik, folder (nowy podfolder, gdy folder nie jest pusty, jak w samouczkach), asembler (wbudowany, ACME, 64tass) i maszynę (auto, C64, VIC-20, Plus/4, C128, X16), a opcjonalnie 10- lub 30-sekundowe śledzenie w VICE (`internal/prgtrace`: dane o wykonaniu z profilera działającego programu oznaczają rozkazy jako kod). Sam program w BASIC-u daje projekt `.bas` (dialekt znaleziony przez detokenizację i ponowną tokenizację); każdy inny daje `src/main.asm` i `src/equates.asm`: zejście rekurencyjne od celów SYS, adresu ładowania i wektorów IRQ/BRK/NMI ustawianych przez kod, kończone na RTS, RTI, BRK i JMP, skoki pośrednie są zgłaszane; reszta jako dane (`!byte`, `!text`, `!fill`); etykiety dla celów skoków, rozgałęzień i danych; nazwy z dokumentacji pamięci dla adresów poza programem; nieudokumentowane rozkazy zostają danymi. Projekt jest budowany i porównywany z oryginałem; różnica to uwaga w pasku stanu i w README projektu. Pliku programu nigdy nie kopiuje się do projektu.
- **Git**: znaczniki zmian w rynnie i diff obok (Porównaj z HEAD) oraz **panel Git** (panel pod edytorem, menu Git, Ctrl+Shift+G, Cmd+9 na Macu, gdzie Cmd+Shift+G to Znajdź poprzednie). Panel korzysta wyłącznie z zainstalowanego gita użytkownika (`tools.git`) i jego własnych poświadczeń (credential helper, gh, SSH, pęk kluczy): PageZero nigdy nie pyta o hasło ani go nie zapisuje, a gdy git potrzebuje interaktywnego logowania, pokazuje komunikat gita z podpowiedzią, jak skonfigurować credential helper lub SSH (`GIT_TERMINAL_PROMPT=0`, brak terminala sterującego). Zakres: stan repozytorium (gałąź, przed/za upstreamem, merge/rebase w toku), pliki pogrupowane na w poczekalni / zmienione / nieśledzone / w konflikcie, dodawanie i zdejmowanie z poczekalni (plik lub wszystko), odrzucanie zmian z potwierdzeniem, diff pliku, commit i amend, pull (domyślnie tylko fast-forward; `[git] pull` pozwala wybrać rebase lub merge), push (z ustawieniem upstreamu dla nowej gałęzi), fetch, lista gałęzi (utwórz, przełącz, usuń z potwierdzeniem), historia bieżącej gałęzi z diffem commita, merge i rebase wybranej gałęzi, tagi (lista, utworzenie lekkiego lub z adnotacją, usunięcie z potwierdzeniem, push), stash (zapis z komunikatem, lista, apply, pop, drop z potwierdzeniem), cherry-pick i revert commita wybranego w historii (bieżącej lub innej gałęzi), podmoduły (lista stanu, init i update, rekurencyjnie; dodawanie z adresu https, ssh, `git@host:ścieżka` lub `file:///` do folderu wewnątrz projektu oraz usuwanie przez deinit, `git rm` i wpis w `.git/modules`, oba po potwierdzeniu; zasady protokołów gita zostają: `ext::` odrzucane, `file://` jak w domyślnej konfiguracji gita, z wyjątkiem adresu wpisanego przez użytkownika przy dodawaniu), dodawanie, zdejmowanie i odrzucanie pojedynczych hunków i zaznaczonych linii z diffa, Ctrl/Cmd+Enter zatwierdza commit, podpowiedź przy błędzie klucza hosta ssh (połącz się raz z terminala albo `ssh-keyscan`), kontynuacja i przerwanie merge, rebase, cherry-pick lub revert, utworzenie repozytorium w folderze projektu oraz klonowanie adresu do folderu i otwarcie go jako projektu. Bezpieczeństwo: git uruchamiany z listą argumentów (bez powłoki), z `--` przed ścieżkami i z `GIT_LITERAL_PATHSPECS`, ścieżki sprawdzane względem korzenia repozytorium, nazwy gałęzi zaczynające się od `-` odrzucane, adresy `ext::` i opcje zamiast adresu odrzucane; panel działa tylko w zaufanym folderze (jak kompilatory, patrz „Zaufane foldery”) i nigdy z ścieżki podanej w plikach projektu; limity czasu i anulowanie dla operacji sieciowych, ograniczony i walidowany wynik (porcelain v2 `-z`); git działa poza wątkiem UI, a stan odświeża się przy zapisie, fokusie i po operacjach, bez pętli odpytywania. Każdy szablon projektu ma domyślny `.gitignore` (katalog `build/`, śmieci systemów, pliki tymczasowe edytorów; zasoby projektu nie są ignorowane).
- **Projekt na wielu komputerach**: projekt łączy kod, muzykę, grafikę, zestawy znaków i obrazy dysków; leży w repozytorium GitHub albo w jednym pliku `.pzproj` (zip z manifestem: wersja formatu, nazwa, lista plików z rozmiarami i SHA-256; bez ścieżek bezwzględnych, z poszanowaniem `.gitignore` i katalogu `build/`). Import rozpakowuje do pustego folderu i sprawdza każdy wpis (ścieżki, linki, limity, hashe). **Kontrola przenośności** (przed eksportem i na żądanie) zgłasza w panelu Problems ścieżki bezwzględne, litery dysków, foldery domowe, ścieżki programów, ścieżki wychodzące poza projekt, kolizje wielkości liter, nazwy niedozwolone w Windows i pułapki końców wierszy, z szybką poprawką tam, gdzie jest oczywista.
- **Import z innych IDE**: `file.importProject` czyta solucję lub projekt C64 Studio (`.s64`, `.c64`, plik z kawałków) albo projekt CBM prg Studio (`.cbmprj`, XML) parserami liniowymi z limitami (pliki projektu 4 MB, kopiowane pliki 16 MB, najwyżej 5000 plików i 64 projekty) i zapisuje projekt PageZero w nowym folderze: `pagezero.toml` (target z pliku głównego, ID asemblera, źródła w kolejności budowania, konfiguracje jako profile `debug` i `release` z liczbowymi definicjami), źródła, makra BASIC zamienione na sekwencje tokenizera, projekty zestawów znaków i duszków jako surowe `.bin`, pozostałe pliki edytorów skopiowane oraz `IMPORT.md` (zmapowane, przekonwertowane, skopiowane, pominięte, ostrzeżenia). Oryginały nigdy nie są zmieniane; ścieżki są względne albo odrzucone (bezwzględne, litery dysków, `..`); obcy plik nie może wskazać programu ani polecenia. Kod przeniesiony z C64 Studio (MIT) jest wymieniony w `THIRD_PARTY_NOTICES.md`.
- **Ustawienia (okno)**: ścieżki narzędzi (VICE, Java/KickAss, ca65, DASM, oscar64, llvm-mos, Prog8, TRSE, exomizer, sidreloc…) z przyciskiem „Wykryj”, opcje VICE i język; zapisywane do pliku ustawień użytkownika, nigdy do projektu.
- **Narzędzia i emulatory (okno)**: `Narzędzia > Narzędzia i emulatory…` (także w palecie) wymienia każdy program zewnętrzny i plik danych, który PageZero obsługuje (VICE dla każdej maszyny i jego ROM-y, asemblery, kompilatory C, Prog8, MOSpeed, Java, pakery, clangd, git, sidreloc, trackery, HVSC, obrazy rozszerzeń BASIC oraz obrazy języków planowanych później: COMAL 80, C64 Logo, Oxford Pascal, Pascal 64, durexForth) z jego stanem (jest, z wersją i ścieżką; brak; za stara wersja; nie działa), licencją i stroną domową. Instalacja darmowych narzędzi: Homebrew (macOS) i winget (Windows) uruchamiane po potwierdzeniu, które pokazuje dokładne polecenie, z wynikiem na bieżąco w ograniczonym dzienniku w oknie; polecenia apt, dnf i Scoop są tylko pokazywane i kopiowane (bez sudo, bez hasła, bez powłoki); bezpośrednie pobranie tylko dla wydań, które wolno rozpowszechniać, z oficjalnym adresem https, przypiętą wersją i przypiętym SHA-256, pobierane systemowym curl (tylko https, także przy przekierowaniach; PageZero nie ma własnego kodu TLS) i sprawdzane przed rozpakowaniem do własnego folderu narzędzi PageZero (bez uprawnień administratora, bez ścieżek poza folderem, bez dowiązań). Programy komercyjne tylko do wskazania (własna kopia). Wyjątek dla MEGA65: darmowe Open-ROMs (LGPL-3.0-or-later, github.com/MEGA65/open-roms, adres https przypięty do commita, z przypiętym SHA-256 i dokładnym rozmiarem; wersją w oknie jest commit i data), które okno może pobrać jako `images.mega65_rom` (ustawiane tylko, gdy puste); uruchamiają tylko programy trybu C64, więc uruchomienie na MEGA65 programu ładowanego od `$2001` (BASIC 65) z tym obrazem jest odrzucane komunikatem, że potrzebny jest prawdziwy ROM MEGA65, który użytkownik musi wskazać sam. Wskaż zapisuje ścieżkę w pliku ustawień użytkownika. Na macOS pobrane pliki dostają oznaczenie kwarantanny, a PageZero pyta, zanim je usunie. Komunikat o brakującym narzędziu (VICE, asembler, kompilator, Java…) ma przycisk „Zainstaluj lub wskaż…”, który otwiera okno na tym narzędziu. Bez telemetrii i bez sprawdzania w tle: sieć tylko przy instalacji potwierdzonej przez użytkownika.

## Pomoc i narzędzia

Cała dokumentacja jest wbudowana i działa offline: F1 na dowolnym słowie otwiera jego opis w panelu obok, z przykładem do wklejenia.

**Help (F1 / hover)**

- Słowa kluczowe BASIC V2 i dialektów: składnia, skrót (`pO`), token, przykład, typowe błędy.
- Opkody 6502 (z nielegalnymi): tryby, bajty, cykle, flagi, pułapki (np. `JMP ($xxFF)`).
- Mapa pamięci C64: każdy rejestr VIC-II/SID/CIA z bitami, wektory, zero page używana przez BASIC i KERNAL.
- **Każda komórka pamięci, wszędzie**: wbudowana dokumentacja każdego z 65536 adresów (RAM, zero page, stos, wektory, pamięć ekranu i kolorów, ROM BASIC i KERNAL, I/O), z rolą komórki w każdej konfiguracji `$01` i, dla rejestrów, znaczeniem każdego bitu. Dostępna z menu kontekstowego („Komórka pamięci: $D020 …”) oraz pod F1 / hover przy każdym odwołaniu do adresu, niezależnie od języka i kontekstu: liczba w dowolnym zapisie (`$D020`, `53280`, `0xD020`, `%1101…`, `&HD020`), wyrażenie adresowe (`$D000+32`, `VIC+$20`), nazwa kodowa komórki (`EXTCOL`, `BORDER`), stała, etykieta, makro lub `#define`, które się na nią rozwiązuje (własne w projekcie oraz z nagłówków i bibliotek: cc65 `VIC.bordercolor`, Prog8 `c64.EXTCOL`, symbole KickAssemblera/ACME/64tass), a także argumenty `PEEK`/`POKE`/`SYS`/`WAIT` w BASIC. Rozwiązywanie korzysta z tych samych informacji o symbolach co completion i podgląd 6502; gdy wartości symbolu nie da się ustalić statycznie, menu mówi to wprost zamiast zgadywać.
- KERNAL i BASIC ROM: procedury (`CHROUT` `$FFD2` …), wejście/wyjście w rejestrach.
- Dyrektywy każdego asemblera, biblioteki cc65/oscar64, Prog8.
- Treść pisana własnymi słowami lub z licencją pozwalającą na dołączenie; źródła podane.
- **Strona pomocy z przykładem**: F1 na słowie kluczowym BASIC-a, rozkazie 6502 (także nielegalnym), dyrektywie (ACME, 64tass, KickAssembler, ca65, DASM), słowie biblioteki oscar64 lub Prog8 otwiera stronę z opisem, składnią, typowymi błędami i przykładem; przycisk „Wstaw przykład” wkleja go w miejscu kursora w dialekcie pliku. Słowa Simons' BASIC i TSB też mają strony (oraz `$`, `%` i `@`), `* =` otwiera stronę początku programu, a najechanie na dyrektywę pokazuje jej stronę. Teksty po angielsku i po polsku; dane wczytywane leniwie.
- **Encyklopedia** (Pomoc > Encyklopedia, paleta, F1): wbudowana encyklopedia C64 o kodzie, sztuczkach i mechanizmach, po angielsku i po polsku, pisana dla PageZero na podstawie oficjalnej dokumentacji i nauki z kodu dostępnego w sieci (nic nie jest kopiowane dosłownie). Każde hasło ma ideę, opis krok po kroku, w którym każdy blok kodu jest uruchamialnym projektem kroku (asembler wbudowany; Wstaw w miejscu kursora, Otwórz krok jako projekt, Uruchom krok z folderu tymczasowego w VICE), zrzuty ekranu zrobione z kroków w VICE (`tools/encshots`), tabelę ewolucji algorytmu z liczbą cykli sprawdzaną przez testy na rdzeniu 6502 i w gutterze, pułapki, źródła i odnośniki. Wyszukiwanie własnym liniowym indeksem odwróconym (słowa, tagi, adresy, mnemoniki, polskie znaki bez ogonków) i filtr tagów; F1 na komórce pamięci lub mnemoniku pokazuje powiązane hasła. Jeden plik tekstowy na hasło, wbudowany skompresowany, wczytywany przy pierwszym otwarciu. Format: `docs/encyclopedia.md`.

**Prowadzenie programisty**

- **Pasek podpowiedzi**: jeden cichy wiersz pod edytorem z następnym krokiem (nowy projekt, kod, build, uruchomienie, debugger) oraz podpowiedziami po zdarzeniach: pierwszy błąd buildu, błąd w czasie działania, przerwanie rastra bez potwierdzenia, wolna pętla wskazana przez lint wydajności. Każda podpowiedź ma „Nie pokazuj więcej” i zamknięcie; ustawienie `[guide] enabled` (Pomoc > Pokazuj podpowiedzi) wyłącza całość. Bez okien, które zabierają fokus i bez timerów w spoczynku.
- **Interaktywne samouczki** (pierwszy projekt: duszek narysowany w edytorze grafiki, melodia z przerwania rastra, debugger, zmiana piksela na żywo i paczka `.pzproj`; BASIC: powitanie, kolory ramki, pętle, duszek; asembler: migająca ramka, pasek rastra, ruch duszka, debugger; oraz siedem uczących obsługi IDE: każda komórka pamięci wyjaśniona, cykle i budżet rastra, znaki i ekran, testy jednostkowe 6502, wydanie programu z obrazem dysku i inspektorem `.prg`, detektyw debuggera, profiler i oś rastra): dane (TOML) w panelu bocznym, każdy krok ma cel sprawdzany automatycznie (tekst w buforze lub w wybranym pliku projektu; kod, który użytkownik ma wpisać, musi być w całości, a jego ostatni wiersz zakończony klawiszem Enter, plik z narysowanymi pikselami, udany build, uruchomienie, start debuggera, ustawiony punkt przerwania, trafienie w niego, krok, pokazana karta panelu, eksport paczki, wartość pamięci odczytana z działającego VICE i jej zmiana, pokazany widok, panel pomocy na danej komórce pamięci, przebieg testów 6502 zaliczony lub z błędem, wynik profilera, oś rastra). Teksty, które samouczek wpisuje do projektu, są w języku interfejsu. Samouczek zakłada projekt w nowym lub pustym folderze (wybranym w natywnym oknie wyboru folderu; pusty folder jest używany wprost, w folderze z plikami powstaje podfolder `pagezero-tutorial-<id>`; bez okna wyboru pole tekstowe z domyślnym folderem tymczasowym) i nigdy nie dotyka istniejących projektów.
- **Biblioteka przykładów** (`Pomoc > Przykłady...`): 27 małych, opisanych, działających projektów, z których każdy uczy jednej techniki, wbudowanych skompresowanych (około 38 KB): asembler C64 (pasek rastra, stabilny raster, duszek i joystick, multiplekser duszków, płynny scroller, własny zestaw znaków, rysowanie w bitmapie, efekty SID, odtwarzacz muzyki, klawiatura przez KERNAL i CIA, wczytywanie z dysku, liczby losowe z SID, mnożenie i dzielenie, makra 16-bitowe w składni 64tass), BASIC V2 (grafika PETSCII, duszek, dźwięk), strukturalny BASIC, C z cc65 oraz po jednym dla X16, Plus/4, VIC-20, Turbo Rascala, durexForth, COMAL i Logo (te cztery oznaczone jako wymagające swojego narzędzia lub obrazu). Okno ma pole szukania, filtry według maszyny, języka i tematu, podgląd README lub głównego źródła, „Otwórz jako projekt" (folder wybrany w natywnym oknie; w folderze z plikami powstaje podfolder `pagezero-example-<id>`; nic nie jest nadpisywane i żadna ścieżka nie wychodzi poza folder) oraz „Uruchom" (z folderu tymczasowego). Tytuły i opisy są po angielsku i po polsku. Testy budują każdy przykład, porównują asemblerowe z prawdziwymi ACME i 64tass i uruchamiają kilka w prawdziwym VICE (opcjonalnie).

**Narzędzia**

- Generator tablic: sinus/cosinus, krzywe, tablice mnożenia, adresy linii ekranu; podgląd wykresu, eksport w składni języka pliku.
- Projektant pasków rastra i kolorów: gradienty w palecie C64, eksport jako tablica kolorów.
- Edytor tekstu przewijanego i fontów (scroller), konwerter tekst ↔ PETSCII / screen code.
- Kalkulator programisty: hex/dec/bin, adresy banków VIC, wartości `$D018`, timery CIA dla zadanej częstotliwości, nuty → rejestry SID.
- Edytor hex dowolnych plików z podglądem jako grafika.
- Disassembler `.prg` z interaktywnym oznaczaniem kodu i danych, eksport do źródła.
- Lint wydajności 6502: przejście przez granicę strony w ciasnej pętli, `JSR`+`RTS` zamiast `JMP`, nieużywane etykiety.
- **Skrypty użytkownika (Lua)**: pliki `.lua` w folderze `scripts` folderu konfiguracji użytkownika i projektu rejestrują polecenia (`pz.command`), które pojawiają się w palecie poleceń i w Narzędzia > Skrypty. Skrypty projektu wczytujemy tylko z zaufanego folderu; projekt nigdy nie wskazuje programu, a skrypt nie może żadnego uruchomić. Piaskownica: Lua 5.1 tylko z podstawowymi funkcjami (bez wczytywania plików i modułów), `string`, `table` i `math`; bez `os`, `io`, `debug`, `package` i `coroutine`. Każde uruchomienie ma świeży stan, limit czasu (3 s dla polecenia, 1 s przy wczytywaniu), limit pamięci, ograniczony stos wywołań oraz ograniczone napisy i wyjście. API `pz` czyta i zastępuje tekst i zaznaczenie pokazanego pliku (zmiana trafia do edytora w wątku okna jako jeden krok cofania i tylko wtedy, gdy plik nie zmienił się w czasie działania skryptu), pokazuje komunikat na pasku stanu, czyta pliki i listuje foldery projektu (tylko do odczytu, ścieżki nigdy nie wychodzą poza folder projektu) i podaje symbole pliku. Błędy i wypisane wiersze trafiają do panelu Problemy z plikiem i wierszem.

## Co przenosimy z C64 Studio

Logika pluginu (ok. 9 tys. linii Pythona + JS) i jego ponad 2000 testów to gotowa specyfikacja zachowania: przepisujemy do Go moduł po module, a testy stają się korpusem zgodności (te same wejścia, te same bajty).

| Moduł pluginu | Co robi dziś | W PageZero |
| --- | --- | --- |
| `opcodes.py`, `parse.py` | tabela 6502, tryby adresowania, cykle, parsowanie linii | pakiet `m6502` (+ nielegalne opkody) |
| `assemblers.py` | wykrywanie ACME/64tass/KickAss/ca65, uruchamianie, błędy | `toolchain` (adaptery zewnętrzne) + `zpasm` |
| `listing.py`, `dbgfile.py` | mapa adres ↔ linia z listingów i pliku dbg ld65 | `debuginfo` (wspólny format dla wszystkich języków) |
| `c64map.py` | opis adresów C64 dla hover | `docs` (rozszerzony o bity rejestrów) |
| `disasm.py` | disassembler | `m6502` |
| `debugger.py`, `dbg_backend/` | monitor binarny VICE, breakpointy, warunki, watchpointy, render ekranu | `vice` + `debugger` |
| `cc65.py`, `cgen.py`, `cview.py`, `cheaders.py`, `csupport.py` | build C, panel 6502 Code, nagłówki, clangd | `lang/c` + panel 6502 |
| tokenizer/renumber/`.sbas` (`basicsupport.py` i in.) | BASIC V2 bajt w bajt z petcat, strukturalny BASIC, debug BASIC przez `$A7D8` | `lang/basic` (+ tabele dialektów) |
| `gfx.py`, `gfxpanes.py`, `web/gfx_logic.js`, `sprite.py` | edytory charset/screen/sprite, zapis z zachowaniem układu źródła | `gfx` (natywne widgety Gio) |
| `main.py` | spinanie z Untitled 3000 | znika — zastępuje go rdzeń IDE |

Lekcje, które zostają regułami: brak regexów mogących być kwadratowe (test na patologicznych wejściach), walidacja każdej wiadomości z procesów zewnętrznych, ścieżki Windows i CRLF od pierwszego dnia, brak ROM w repo i na zrzutach, `-sounddev dummy` dla VICE w testach (zawieszanie przy init audio).

## Roadmapa

Pięć faz w kolejności zależności, bez dat. Kluczowa bramka to parytet z pluginem po fazie 3: od niej Untitled 3000 nie jest już potrzebny do pracy nad C64.

_Roadmapa (diagram w dokumencie źródłowym):_

1. **F0 Fundament**: rdzeń edytora, projekt i build, BASIC V2 i `.sbas`, asemblery zewnętrzne, uruchamianie w VICE. Bramka: budżety lekkości w CI.
2. **F1 Debugger**: monitor binarny, breakpointy i watchpointy, pamięć, I/O, ekran, debug BASIC, stos i historia.
3. **F2 Grafika**: charset i PETSCII, sprite'y i animacje, bitmapy hires/MC, import PNG, edycja na żywo.
4. **F3 Języki**: wbudowany zpasm, C (cc65, oscar64, llvm-mos), Prog8, panel 6502, mapa pamięci. Bramka: parytet z C64 Studio.
5. **F4 Pełnia**: SID, SFX i HVSC, Simons' BASIC i TSB, profiler i oś rastra, MOSpeed (BASIC → 6502), Ultimate 64, `.crt`. Bramka: wydanie 1.0.

Bramka „budżety lekkości w CI” przychodzi pierwsza celowo: łatwiej pilnować 300 ms i 75 MB od początku, niż odchudzać gotowe IDE. Parytet = przechodzą przeniesione testy C64 Studio.

## Otwarte pytania

- [x] **Licencja**: zdecydowane — GPL-3.0-or-later (i tak wymusza ją reSIDfp/libsidplayfp).
- [ ] **Nazwa**: zdecydowane — PageZero („ZeroPage” zajmuje aplikacja do markdown na iOS). Przed publikacją zostaje sprawdzenie GitHuba (ścieżka modułu Go), znaków towarowych i domen.
- [x] **Własny emulator?** Zdecydowane: nie, VICE zostaje jedynym emulatorem (dobry, stabilny, działa). Mały rdzeń 6502 do testów jednostkowych procedur asm (wejście → wyjście → cykle) to nie emulator; jest zrobiony, zob. „Testy jednostkowe 6502” przy podglądzie 6502.
- [x] **Kompilator BASIC → 6502 (zpbc)**: zdecydowane — najpierw MOSpeed, bo tak jest szybciej. To gotowy kompilator, więc piszemy tylko adapter: uruchomienie, błędy, podgląd wygenerowanego asemblera i mapowanie linii (o ile da się je odczytać z jego wyjścia). Własny zpbc dopiero, jeśli MOSpeed nie wystarczy.
- [x] **Java jako zależność** (KickAssembler, Prog8, MOSpeed): zdecydowane — tylko opcjonalna, wykrywana z ustawień użytkownika.
- [x] **Na żywo podczas działania programu**: zmierzone (VICE 3.x, x64sc, PAL, program zliczający pętle; `PAGEZERO_VICE_TESTS=1 go test ./internal/vice -run RealLiveReadCost -v`). Jeden odczyt razem z następującym po nim wznowieniem trwa 11-13 ms niezależnie od rozmiaru (średnio; 95. percentyl 20-26 ms, najgorszy 37 ms): kosztem jest uścisk dłoni stop-i-ruszaj monitora, nie kopiowanie. Utracona emulacja: 1 KB przy 10 odczytach/s ok. 0-1,4 %, 1 KB przy 25/s 2,4 %, 64 KB przy 10/s 1,9 %, 64 KB przy 25/s 4,7 % (szum ok. 1,5 %). Czyli tanio: zdecydowane, podgląd na żywo kart Pamięć i Ekran wchodzi, domyślnie wyłączony (`[debug] live_preview`, `live_preview_hz` 1-25, domyślnie 5; karta Ekran robi cztery odczyty na odświeżenie). Czyta tylko gdy program działa, dok jest widoczny i wybrana jest jedna z tych kart.
- [x] **C128 / VIC-20 / Plus/4**: zdecydowane — poza zakresem MVP, ale docelowo tak. Dlatego wszystko, co zależy od maszyny (mapa pamięci i help, tryby grafiki, tokeny BASIC 3.5/7.0, emulator VICE: x64sc / x128 / xvic / xplus4), siedzi w profilu maszyny, a nie jest wpisane na sztywno w rdzeń. Aktualizacja 2026-12-08: VIC-20 jest drugą maszyną, na której programy działają (`machine = "vic20"`, VICE `xvic`, rozszerzenie RAM w kluczu projektu `expansion`: none, 3K, 8K, 16K, 24K, 32K, przekazywane do `xvic -memory`; mapa pamięci dla każdego rozszerzenia, rejestry VIC i VIA, szablon). To, co ma tylko C64 (SID, edytory grafiki i eksport kafelków, Ultimate, C, Prog8, rozszerzenia BASIC-a, debugowanie BASIC-a, ROM-y C64 w testach 6502), jest wyłączone w projekcie VIC-20. Aktualizacja 2026-12-09: Plus/4 (`machine = "plus4"`, VICE `xplus4`, BASIC 3.5 od $1001) i C128 w trybie C128 (`machine = "c128"`, VICE `x128 +go64`, BASIC 7.0 od $1C01) też są maszynami, na których programy działają: szablony BASIC i kodu maszynowego, domyślnie BASIC maszyny projektu, debugowanie kodu maszynowego, dokumentacja pamięci po angielsku i po polsku (strona zerowa, mapa pamięci, tablice skoków ROM-u, TED; dodatki VIC-IIe, MMU pod $D500 i $FF00, porty VDC, SID, CIA), panel I/O i podpowiadanie nazw rejestrów. Ich przełączanie banków (przełącznik ROM/RAM TED-a, MMU C128) nie jest portem procesora: mapa pamięci i dokumentacja pokazują konfigurację po włączeniu i notkę, jak się ją przełącza. To, co ma tylko C64, jest wyłączone jak w projekcie VIC-20. Ekran VDC, Z80 i tryb 2 MHz C128 nie są modelowane. Aktualizacja 2026-12-09: Commander X16 (`machine = "x16"`) też jest maszyną, na której programy działają, we własnym emulatorze x16emu (`[vice] x16` w ustawieniach, `-prg -run -scale 2`), nie w VICE: domyślnie X16 BASIC (V2 plus słowa `$CE` z ROM-u X16), 65C02 we wbudowanym asemblerze i opcje procesora ACME, 64tass i ca65 (cel `cx16`), C przez cel `cx16` cc65, szablony BASIC i kodu maszynowego, dokumentacja pamięci po angielsku i po polsku (strona zerowa z rejestrami banków i r0-r15, mapa pamięci z bankowanym RAM-em i ROM-em, tablica skoków KERNAL-a, VIA, VERA, YM2151), panel I/O i podpowiadanie nazw rejestrów. x16emu nie ma zdalnego interfejsu, więc debugger PageZero nim nie steruje: Debug uruchamia własny debugger x16emu na pierwszym breakpoincie. To, co ma tylko C64, jest wyłączone jak w projekcie VIC-20, poza C (cc65) i ca65. Aktualizacja 2026-12-09: MEGA65 (`machine = "mega65"`) też jest maszyną, na której programy działają, w emulatorze xmega65 z projektu Xemu (`[vice] mega65`, `-besure -fastboot -rom <ROM> -prg <plik>`), nie w VICE. ROM MEGA65 jest chroniony prawem autorskim i nigdy nie jest częścią PageZero: użytkownik ustawia `images.mega65_rom` (bez niego Uruchom jest odrzucane); darmowe Open-ROMs uruchamiają tylko programy trybu C64. Domyślnym BASIC-iem jest BASIC 65 (V2, słowa BASIC-a 10 i MEGA65, tokeny od $CC i z przedrostkami $CE/$FE, sprawdzone z petcat -w65), ładowany od $2001; 45GS02 (rejestry Z i B, skoki 16-bitowe, instrukcje na słowach, płaskie wskaźniki [zp],Z i 32-bitowe instrukcje quad za swoimi przedrostkami) jest we wbudowanym asemblerze, ACME (`--cpu m65`) i 64tass (`--m45gs02`), z cyklami z MEGA65 Book na marginesie, w podpowiedziach, deasemblacji i stronach F1. Szablony (BASIC 65 i hello w 45GS02), dokumentacja pamięci po angielsku i po polsku (RAM banku 0, VIC-IV, cztery SID-y, DMAgic, jednostka arytmetyczna, CIA, tablica skoków KERNAL-a), mapa pamięci i podpowiadanie nazw rejestrów. Jedyny zdalny interfejs Xemu (uartmon) na Windows nasłuchuje na wszystkich interfejsach i ma jeden breakpoint, więc PageZero uruchamia programy MEGA65, ale ich nie debuguje. To, co ma tylko C64, jest wyłączone jak w projekcie VIC-20, podobnie C i ca65.
