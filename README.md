# KST Tools — Loja de jogos + Host de exploit pro PS4

Um programa **só** que roda no seu PC (ou num aparelho ligado na sua rede) e faz
**duas coisas** pro seu PS4 já desbloqueado:

1. **Hospeda o jailbreak** — o navegador do PS4 abre o seu PC e refaz o desbloqueio,
   **sem depender da internet** nem do site original.
2. **É uma loja de jogos** — você solta os `.pkg` numa pasta, abre a loja no navegador
   e, num clique, o jogo é **instalado direto no PS4 pela rede** — **sem SSD, sem pen
   drive, sem ficar copiando arquivo**.

![A loja do KST Tools, com o botão "Instalar no PS4"](docs/prints/loja.jpg)

> ⚠️ **Uso pessoal e local.** Isto foi feito pra usar **em casa, na sua própria rede,
> no seu próprio console**, que é seu e já foi desbloqueado via GoldHEN. **Nada sai pra
> internet**: os jogos ficam só no seu computador e só o seu PS4, na sua rede, enxerga a
> loja. Este projeto **não** distribui jogos nem incentiva pirataria — ele só organiza e
> instala o que **já é seu**. Os exploits têm seus autores originais (veja **Créditos**).

---

## O objetivo (por que isso existe)

Instalar jogo no PS4 desbloqueado normalmente dá trabalho: ou você **copia pra um
SSD/pen drive** e fica passando de um lado pro outro, ou depende de **app e internet**.
E o jailbreak por navegador geralmente precisa **acessar um site na internet** toda vez.

O KST Tools resolve os dois de uma vez, **tudo dentro da sua casa**:

- Os jogos ficam numa **pasta no PC**. Você abre a loja, acha o jogo pela capa e clica
  **Instalar no PS4**. Ele vai pela **rede Wi-Fi**, direto — sem SSD.
- O desbloqueio também fica **no seu PC**. O PS4 abre o navegador no seu endereço e
  pronto. Rápido e offline.

### Deixar sempre ligado (o seu cenário)

A ideia é deixar o programa rodando num aparelho que fica ligado (um PC num canto, por
exemplo **no quarto**) e, de **qualquer outro lugar da casa** (a sala, por exemplo),
abrir a loja pelo navegador do celular, do notebook ou do próprio PS4 — todos na mesma
rede. O programa ainda **se anuncia sozinho na rede** (um "beacon"), então o PS4 acha o
endereço sem você digitar nada.

---

## O que ele faz (duas portas, um programa só)

Tudo roda numa porta só, a **8080**:

| Endereço | O que é |
|----------|---------|
| `http://<IP-do-PC>:8080/` | **A loja** — interface web, lista de jogos, downloads dos `.pkg` e a **instalação pelo BinLoader do GoldHEN**. |
| `http://<IP-do-PC>:8080/destrava/` | **A destrava (jailbreak)** — o site do GamerHack (pasta `exploit/`). Dá pra chegar nele pelo botão **Destravar** no topo da loja, sem digitar. |

> **Opcional:** o programa também pode servir a destrava na **porta 80 crua**
> (`http://<IP-do-PC>/`, o endereço "pelado" clássico do PS4). Isso é só um extra — se a
> porta 80 estiver ocupada por outro programa, **não tem problema**: a destrava continua
> funcionando em `/destrava/` na 8080. Para ligar o extra, veja as flags em *Como usar*.

**GoldHEN incluído:** `2.4b19.3` ·
**Firmwares:** `5.05` `6.72` `7.XX` `8.XX` `9.XX` `10.XX` `11.XX` `12.XX` `13.XX` `14.00` `14.02`

---

## Como instala sem SSD (o pulo do gato)

A instalação é feita pelo **BinLoader do GoldHEN** (uma porta que o GoldHEN deixa aberta
no PS4). Na prática:

- Você **não precisa** abrir nenhum app de instalação no console — nem o "Remote Package
  Installer". A loja fala direto com o GoldHEN.
- O PS4 **baixa o `.pkg` do seu PC pela rede** e instala sozinho.
- Você acompanha o **progresso** na própria loja.

Pra isso funcionar, a loja só precisa saber o **IP do PS4** (tem um botão **Procurar**
que acha ele na rede) e a **pasta dos jogos**:

![Tela de configurações: pasta dos jogos, IP do PS4 e teste do BinLoader](docs/prints/configuracoes.jpg)

---

## A biblioteca de jogos

Qualquer pessoa da casa pode **soltar um `.pkg` na pasta** e ele já aparece na loja, com
capa, tamanho e categoria (PS4, Emuladores, Utilitários). Não precisa reiniciar nada — a
loja relê a pasta a cada abertura.

![A biblioteca com vários jogos e capas](docs/prints/biblioteca.jpg)

### Onde colocar cada coisa

A pasta dos jogos (fora do git — é conteúdo **seu**, local) fica organizada assim:

```
Games/
  ps4/          jogos de PS4                 -> aba PS4
  emuladores/   Dolphin, PS4SX2, RPCS3...    -> aba Emuladores
  utilitarios/  RPI, PS4-Xplorer...          -> aba Utilitários
  _loja/        a própria loja em .pkg       -> aba Utilitários
  roms/         ROMs e BIOS dos emuladores   (não são .pkg: não aparecem na
                loja, só na tela de arquivos pra baixar)
  meta.json     descrições que aparecem na interface
```

A **categoria** sai da primeira pasta do `.pkg`. Um `meta.json` na pasta dos jogos
permite ajustar categoria e descrição por arquivo:

```json
{
  "jogos/Meu Jogo.pkg": { "category": "PS4", "description": "Texto livre" }
}
```

---

## Como usar

1. **Compilar o programa** (gera o `.exe` dentro de `bin/`):

   ```powershell
   .\build.ps1
   ```

2. **Rodar**:

   ```powershell
   .\bin\kst-tools.exe
   ```

   Ele sobe as duas portas e mostra no terminal os endereços (ex.: `http://192.168.0.65:8080/`).

3. **Abrir a loja** no navegador (do próprio PC ou de outro aparelho da rede) e, na
   primeira vez, clicar na **engrenagem** pra apontar a **pasta dos jogos** e o **IP do
   PS4** (botão **Procurar** acha sozinho). A config fica em `bin/config.json`.

4. **Soltar os `.pkg`** na pasta certa (ex.: `Games/ps4/`).

5. No PS4, com o **GoldHEN ativo**, escolher o jogo na loja e clicar **Instalar no PS4**.

> **Flags** (opcionais): `-port` (loja, padrão 8080), `-host-port` (exploit, padrão 80;
> use `0` pra desligar) e `-host-dir` (pasta do site do exploit). Se a porta 80 estiver
> ocupada, a loja sobe mesmo assim e o log avisa.

---

## Acessar pela loja (sem digitar endereços)

Depois que o programa está rodando, você faz **quase tudo pela loja**, sem ficar
digitando URL no PS4:

- **Abrir a loja** (de qualquer aparelho na mesma rede — PS4, celular, notebook):
  `http://<IP-do-PC>:8080` (ex.: `http://192.168.0.65:8080`). O endereço certo aparece
  no terminal quando o programa inicia.
- **Destravar (jailbreak) com um toque:** o botão **Destravar** no topo da loja leva o
  navegador do PS4 direto pra página do jailbreak (`/destrava/`) — **sem digitar o
  endereço**. Como fica na mesma porta da loja (8080), funciona **mesmo que a porta 80
  esteja ocupada** por outro programa.
- **Voltar pra lista:** na página da destrava tem um botão **← Voltar para a Loja**. Ou
  seja: entra pela loja, destrava, e volta pra lista de jogos **sem digitar nada**.
- **Arquivos da pasta:** o ícone de pasta no topo abre uma lista simples pra baixar
  qualquer arquivo (útil pras ROMs dos emuladores, que não são `.pkg`).

> **Modo PS4 automático:** o navegador do console é fraco, então a loja detecta o PS4 e
> liga sozinha uma versão **leve** (sem desfoque nem animações pesadas), pra ficar
> fluida. No PC continua a versão completa. Pra ver o modo leve no PC, use `?ps4` no fim
> do endereço; pra forçar o normal, `?pc`.

> O botão **Destravar** aparece sempre que a pasta `exploit/` existe (ela vem no
> projeto). Não depende da porta 80 — a destrava mora em `/destrava/`, na mesma porta da
> loja.

## Estrutura do projeto

```
cmd/
  kst-tools/         programa principal: flags, config, sobe a loja e o host; beacon de rede
  installer-smoke/   ferramenta de linha de comando pra testar a instalação
internal/
  config/            config.json (carregar, salvar, normalizar)
  exploithost/       serve exploit/ sem redirecionar (regras do AppCache do PS4)
  installer/         leitor de PKG/param.sfo e o payload do BinLoader
  server/            a loja: servidor HTTP (um arquivo por assunto)
  testpkg/           monta PKGs falsos pros testes
web/                 interface da loja (vai dentro do exe)
exploit/             site do host do exploit (GamerHack): 505, 672, g2all...
bin/                 executável e config.json (fora do git)
Games/               seus jogos (fora do git)
docs/prints/         as imagens deste README
```

Dentro de `internal/server`, cada arquivo cuida de um assunto (catálogo, capas,
instalação, downloads, progresso, status, configurações, etc.). Os nomes são
autoexplicativos; a tabela de rotas está no topo do `server.go`.

### Testes

```powershell
go test ./...            # tudo
go test -cover ./...     # com cobertura por pacote
```

Os testes **não precisam de PS4** nem de arquivos reais: usam PKGs sintéticos, um
BinLoader falso local e servidores HTTP de teste.

---

## Atualizar o host do exploit

O conteúdo da pasta `exploit/` vem do [GamerHack](https://github.com/GamerHack/GamerHack.github.io).
Pra atualizar, basta **trocar o conteúdo da pasta** — o programa serve direto do disco,
**não precisa recompilar**. O host segue as regras do AppCache do PS4: **nunca
redireciona** (serve o `index.html` da pasta direto) e entrega os `.manifest` sem cache
e com `\` trocado por `/`.

---

## Créditos

Este projeto **não criou** os exploits — ele apenas **organiza e hospeda localmente**.
Todo o mérito e os direitos são dos autores originais:

- **GamerHack** ([@GamerHack93](https://twitter.com/GamerHack93)) — o host de exploits
  do PS4 (pasta `exploit/`). Repositório: <https://github.com/GamerHack/GamerHack.github.io>
- **GoldHEN** — SiSTR0 e colaboradores (o CFW/payload que libera o homebrew e o
  BinLoader usado na instalação): <https://github.com/GoldHEN/GoldHEN>
- **PSFree** — exploit de WebKit (a "porta de entrada" pelo navegador).
- **Lapse** — exploit de kernel (o que de fato libera o acesso ao sistema).
- **WobKot** — exploit de WebKit pras firmwares mais novas.
- E a **toda a cena de PS4** (devs, pesquisadores e testadores) que torna isso possível.

Se algum autor quiser ajuste de crédito ou remoção de algo, é só abrir uma *issue*.

---

## Aviso

Mexer no console é por sua conta e risco. Use **apenas no seu próprio aparelho** e na
**sua própria rede**. Este repositório é a ferramenta (código) para uso **pessoal e
local** — ele **não** inclui jogos. Os `.pkg` são seus e ficam só com você.
