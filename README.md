# ps4fileserver

Servidor no PC que entrega os `.pkg` de uma pasta para o PS4 e manda o
console instalar pelo BinLoader do GoldHEN, sem app aberto no PS4. Tem uma
interface web estilo loja (`http://localhost:8080/`) e a API que o app
**KST - Loja** do PS4 usa.

## Usar

```powershell
.\build.ps1                 # testes + executaveis em bin\
.\bin\ps4fileserver.exe     # abre em http://localhost:8080/ (-port para trocar)
```

Na primeira vez, configure na interface (botao de engrenagem) a pasta dos
jogos e o IP do PS4. A config fica em `bin\config.json`, ao lado do exe.

## Estrutura

```
cmd/
  ps4fileserver/     main: le as flags, abre a config e sobe o servidor
  installer-smoke/   ferramenta de linha de comando para testar a instalacao
internal/
  config/            config.json (carregar, salvar, normalizar)
  installer/         leitor de PKG/param.sfo e o payload do BinLoader
  server/            servidor HTTP (ver o comentario de server.go para as rotas)
  testpkg/           monta PKGs falsos para os testes
web/                 interface (index.html, app.css, app.js), embutida no exe
bin/                 executaveis e config.json (fora do git)
```

Dentro de `internal/server`, um arquivo por assunto:

| arquivo        | o que faz                                                  |
|----------------|------------------------------------------------------------|
| `server.go`    | `Server`, `New` e a tabela de rotas                        |
| `games.go`     | `/api/games` e `/api/icon` (catalogo)                      |
| `cover.go`     | `/api/cover`: capa redimensionada em RGBA cru, com cache   |
| `meta.go`      | categoria pela pasta e o `meta.json` opcional              |
| `install.go`   | instalacao (BinLoader e Remote PKG Installer legado)       |
| `files.go`     | download dos arquivos e listagem de pastas                 |
| `transfers.go` | progresso dos downloads do PS4 (`/api/transfers`)          |
| `status.go`    | `/api/status`, `/api/probe` e o "PS4 visto por ultimo"     |
| `settings.go`  | salvar config e o teste do Remote PKG Installer            |
| `pages.go`     | HTML da interface antiga (`/_config`, `/_arquivos`)        |
| `ui.go`        | serve a interface nova                                     |
| `respond.go`   | respostas JSON/texto com `Content-Length`                  |
| `netutil.go`   | IPs locais e IP do cliente                                 |

## Testes

```powershell
go test ./...                                   # tudo
go test -cover ./...                            # com cobertura por pacote
go test -coverpkg=./... -coverprofile=c.out ./... ; go tool cover -html=c.out
```

Os testes nao precisam de PS4 nem de arquivos reais: usam PKGs sinteticos
(`internal/testpkg`), um BinLoader falso local e servidores HTTP de teste.

## Pasta dos jogos (`Games/`)

Organizacao sugerida para a pasta dos jogos (aqui, `Games/` ao lado do
projeto, fora do git; aponte para ela na configuracao):

```
Games/
  _loja/        a propria KST - Loja         -> aba Utilitarios
  ps4/          jogos de PS4                 -> aba PS4
  emuladores/   Dolphin, PS4SX2, RPCS3...    -> aba Emuladores
  utilitarios/  RPI, PS4-Xplorer...          -> aba Utilitarios
  roms/         ROMs e BIOS dos emuladores (nao sao .pkg: nao aparecem na
                loja, so em /_arquivos para baixar)
  meta.json     descricoes que aparecem na interface
```

Basta soltar o `.pkg` na pasta certa: o servidor rele a pasta a cada pedido,
sem reiniciar.

## Categorias e descricoes

A categoria sai da primeira pasta do `.pkg`: `ferramentas/`, `apps/`,
`_loja/` viram **Utilitarios**; `emuladores/` vira **Emuladores**; o resto,
**PS4**. Um `meta.json` na pasta dos jogos sobrescreve por arquivo:

```json
{
  "jogos/Meu Jogo.pkg": { "category": "PS4", "description": "Texto livre" }
}
```
