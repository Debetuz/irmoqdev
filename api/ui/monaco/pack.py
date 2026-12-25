# Monaco tarqatmasidan kerakli fayllar: python pack.py <package papkasi> monaco.zip (README.md).
import zipfile,sys,os
src=sys.argv[1]; out=sys.argv[2]
keep=["min/vs/loader.js","min/vs/editor/editor.main.js","min/vs/editor/editor.main.css","min/vs/base/worker/workerMain.js",
"min/vs/base/browser/ui/codicons/codicon/codicon.ttf","min/vs/basic-languages/markdown/markdown.js","min/vs/nls.messages.ru.js","LICENSE","ThirdPartyNotices.txt"]
with zipfile.ZipFile(out,"w",zipfile.ZIP_DEFLATED,compresslevel=9) as z:
    for k in keep:
        i=zipfile.ZipInfo(k[4:] if k.startswith("min/") else k,(2024,1,1,0,0,0)); i.compress_type=zipfile.ZIP_DEFLATED; i.external_attr=0o644<<16
        z.writestr(i,open(os.path.join(src,k),"rb").read(),compresslevel=9)
print(os.path.getsize(out))
