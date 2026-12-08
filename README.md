# SK61

Programa para Windows que configura o teclado **SK61 RGB**: teclas, luz, macros e um perfil para cada jogo. É um substituto em português para o driver oficial, gratuito e de código aberto.

*Unofficial open-source configurator for the SK61 RGB keyboard on Windows. The interface is in Portuguese.*

![Tela de teclas, com o teclado em 3D e as opções da tecla Q](docs/teclas.png)

> [!WARNING]
> **Versão de teste.** O programa já leu um SK61 real, e os comandos de gravação são iguais aos do projeto GK6X. A gravação ainda não foi confirmada em um teclado real. Gravar um perfil substitui o que está nele; no FUN60 o app copia antes, no SK61 o teclado não permite.

## O que ele faz

- **Teclas:** muda a função de cada tecla, inclusive com Fn: atalhos, mouse, mídia ou desativada.
- **Iluminação:** cor por tecla, respiração, ciclo e onda. No FUN60, os efeitos nativos (constante, neon, onda, ripple, gotas, cobra, laser, arco-íris, chuva, meteoro e outros), com cor, arco-íris, direção, velocidade e brilho.
- **Magnético (FUN60):** acionamento, soltura, Rapid Trigger com sensibilidade ao descer e ao subir, zonas mortas de cima e de baixo, por tecla ou em todas, mais Snap Tap nativo em pares. O perfil do Valorant fica sem Snap Tap nativo, como manda o jogo.
- **Teste ao vivo (FUN60):** as teclas do desenho 3D afundam conforme a profundidade real, em milímetros.
- **Ajustes do FUN60:** polling, debounce, RT Stab, antitoque acidental, troca de WASD com as setas e um assistente de calibração em dois passos.
- **Macros:** até 63 ações, gravadas no próprio teclado.
- **Perfis:** até 4, que funcionam com o programa fechado. Com ele aberto, o perfil troca sozinho quando o jogo abre. Cada perfil pode ser exportado e importado em um arquivo JSON, nos dois teclados.
- **Automações:** Snap Tap, counter-strafe, função ao segurar e tecla que trava. Precisam do programa aberto.
- **Ícone perto do relógio:** mostra o perfil ativo e troca entre os perfis gravados no teclado sem abrir a janela.

![Tela de iluminação, com o efeito de onda](docs/luz.png)

![Tela Magnético do FUN60 Pro, com acionamento, Rapid Trigger, zonas mortas e Snap Tap nativo](docs/magnetico.png)

## Teclados compatíveis

- **SK61 RGB, com fio:** USB `1EA7:0907`, modelo `656801884`.
- **MonsGeek FUN60 Pro, com fio:** USB `3151:5029`, `3151:502D`, `3151:502F` ou `3151:5030`, modelos `2304`, `2305`, `2464` e `2600`.

O programa confere o modelo antes de gravar e recusa qualquer outro. O seletor no topo da tela troca de teclado.

Antes da primeira gravação no FUN60, o app guarda uma cópia do que está no teclado; é essa cópia que **Restaurar no teclado** devolve. Feche a aba do driver web da MonsGeek (app.monsgeek.com), se estiver aberta, antes de gravar.

**Ainda não confirmado no FUN60:** se a luz fica guardada por perfil. O app manda o perfil antes da luz; se o teclado guardar de outro jeito, as cores podem não seguir o perfil.

## Como usar

1. Baixe `SK61.exe` em [Releases](../../releases). Não precisa instalar. Ele usa o WebView2, que já vem no Windows 11.
2. Feche a janela do driver oficial, se estiver aberta. Ela impede o acesso ao teclado.
3. Escolha o teclado no topo (SK61 ou FUN60 Pro), um perfil, faça as mudanças e clique em **Gravar no teclado**.

O programa não tem assinatura digital, então o Windows pode mostrar um aviso na primeira vez. Se preferir, gere o seu a partir do código.

**Para desfazer:** use **Ajustes > Restaurar no teclado**. Segundo o manual do driver oficial, `Fn + Esc + Q` apaga toda a configuração do teclado.

## Jogos online

Automações e macros podem violar as regras de um jogo e causar expulsão ou banimento. Use por sua conta e risco.

- **Valorant:** as automações desligam quando o jogo abre, e o perfil dele não aceita macros.
- **CS2:** os servidores oficiais expulsam quem usa Snap Tap. O programa não sabe se a partida é local, então desligue antes de jogar online.

O programa não tenta se esconder de anti-cheat, e mudanças nesse sentido não serão aceitas.

## Privacidade

Não há conta nem telemetria. As configurações ficam em `%APPDATA%\SK61`. O WebView2, navegador da Microsoft que desenha a tela, às vezes abre uma conexão própria com a Microsoft.

## Gerar a partir do código

Com [Go](https://go.dev/dl/) 1.27 ou mais novo, na pasta do projeto:

```powershell
go test ./...
go build -trimpath -tags production -ldflags "-H windowsgui -s -w" -o bin\SK61.exe .
```

Os testes não gravam nada no teclado.

| Pasta | Conteúdo |
|---|---|
| `assets` | Tela: HTML, CSS e JavaScript, sem etapa de compilação |
| `internal/kb` | Comunicação com o teclado |
| `internal/fun60` | Comunicação com o FUN60 Pro |
| `internal/profile` | Perfis, luz e macros |
| `internal/auto` | Automações |

O ícone e os dados do `.exe` ficam em `rsrc_windows_amd64.syso`. Para mudar a versão, gere de novo:

```powershell
go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --icon assets/icon.png --manifest gui --product-name SK61 --file-description SK61 --product-version 0.2.0 --file-version 0.2.0
```

## Licença

[MIT](LICENSE). O protocolo do teclado veio do [GK6X](https://github.com/pixeltris/GK6X), de pixeltris, também MIT ([licença](internal/kb/LICENSE-GK6X)).

Projeto independente, sem ligação com o fabricante do teclado nem com os jogos citados.