//go:build !android

package uisrv

import "embed"

//go:embed index.html favicon.ico qrcode.min.js mobile_cert.html style.css editor.bundle.js hljs.bundle.js detail.css detail.js rest.css rest.js web
var uiFS embed.FS

//go:embed assets/qing-cert-magisk-v1.0.0.zip
var embeddedAndroidCertModuleZip []byte
