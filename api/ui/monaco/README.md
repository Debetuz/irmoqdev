# Monaco Editor (Konfiguratorning kod muharriri)

`monaco.zip` - [monaco-editor](https://www.npmjs.com/package/monaco-editor) 0.52.2 (MIT litsenziya, `LICENSE` va
`ThirdPartyNotices.txt` arxiv içida) tayyor `min/vs` tarqatmasidan faqat Konfigurator işlatadigan fayllar:
muharrir, umumiy worker, Markdown va rus tilidagi muharrir matnlari. `api/ui.go` uni `go:embed` bilan dasturga
qöşadi va `/ui/monaco/0.52.2/...` manzilida beradi: internet, Node, npm va yiğiş bosqiçi kerak emas.

Yangi versiyaga ötiş:

1. `https://registry.npmjs.org/monaco-editor/<versiya>` dan `dist.tarball` ni yuklab oling va `dist.integrity`
   (sha512) bilan soliştiring;
2. arxivni oçib: `python api/ui/monaco/pack.py <package papkasi> api/ui/monaco/monaco.zip`;
3. `monacoVersion` ni (`api/ui.go`) va `loader.js` manzilini (`api/ui/configurator.html`) özgartiring;
4. `IRMOQ_UITEST=1 go test ./internal/uitest -run Configurator`.

0.52.2 - AMD `loader.js` bilan işlaydigan oxirgi barqaror tarqatma (keyingi versiyalarda AMD eskirgan deb eʼlon qilingan).
