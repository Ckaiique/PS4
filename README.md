# KST Tools

Um programa so no PC para tudo que o PS4 precisa dele:

| porta  | o que e                                                              |
|--------|----------------------------------------------------------------------|
| `80`   | **host do exploit** (site em `exploit/`, vindo do GamerHack): o navegador do PS4 abre `http://<IP do PC>/` para o jailbreak |
| `8080` | **loja**: interface web, a API do app **KST - Loja**, os downloads dos `.pkg` e a instalacao pelo BinLoader do GoldHEN |

## Usar

```powershell
.\build.ps1             # testes + executaveis em bin\
.\bin\kst-tools.exe     # sobe as duas portas
```

Flags: `-port` (loja, padrao 8080), `-host-port` (exploit, padrao 80; `0`
desliga) e `-host-dir` (pasta do site; padrao `exploit/` ao lado de `bin/`).
Se a porta 80 estiver ocupada, a loja sobe mesmo assim e o log avisa.

Na primeira vez, configure na interface da loja (botao de engrenagem) a pasta
dos jogos e o IP do PS4. A config fica em `bin\config.json`, ao lado do exe.

## Estrutura

```
cmd/
  kst-tools/         main: flags, config, sobe a loja e o host do exploit
  installer-smoke/   ferramenta de linha de comando para testar a instalacao
internal/
  config/            config.json (carregar, salvar, normalizar)
  exploithost/       serve exploit/ sem redirecionar (regras do AppCache)
  installer/         leitor de PKG/param.sfo e o payload do BinLoader
  server/            a loja: servidor HTTP (rotas no comentario de server.go)
  testpkg/           monta PKGs falsos para os testes
web/                 interface da loja (index.html, app.css, app.js), no exe
exploit/             site do host do exploit (GamerHack): 505, 672, 900...
bin/                 executaveis e config.json (fora do git)
Games/               pasta dos jogos (fora do git, ver abaixo)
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

## Host do exploit

`exploit/` e o site do [GamerHack](https://github.com/GamerHack/GamerHack.github.io).
Para atualizar, troque o conteudo da pasta; nao precisa recompilar. O
`internal/exploithost` segue as regras do AppCache do PS4: nunca redireciona
(pasta serve o `index.html` dela direto) e entrega os `.manifest` sem cache e
com `\` trocado por `/`.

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
