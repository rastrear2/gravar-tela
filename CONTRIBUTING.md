# Como contribuir

O Gravar Tela é software livre (GPL-3.0) e aceita contribuições de qualquer pessoa.

- **Defeito ou ideia:** abra uma issue. Diga o sistema (Mac ou Windows, e a
  versão) e o que aconteceu. Se possível, mande também a saída de
  `gravar-tela -listar`.
- **Código:** faça um fork, crie um branch e mande um pull request. Antes de mandar:
  - `gofmt -l .` não lista nada;
  - `go vet ./...` e `GOOS=windows CGO_ENABLED=0 go vet ./...` passam;
  - `go test ./...` passa;
  - grave um vídeo curto no sistema que você mudou e confira o resultado.
- **Estilo:** nomes e comentários em português, frases curtas, explicando o *porquê*.
- **Licença:** ao contribuir, você aceita que o seu código seja distribuído sob
  a GPL-3.0, a mesma do projeto. Inclua o seu nome em `AUTHORS.md` no pull request.
