package api

import (
	"html/template"
	"strings"
)

// topbarCSS is injected into every full-page template after the page's own
// styles, so the primary navigation has one font, size, spacing, and control
// treatment across the app.
const topbarCSS = `
header{
  display:flex;justify-content:space-between;align-items:center;gap:1rem;
  padding:.9rem 1.25rem;border-bottom:1px solid #8884;
  background:transparent;color:inherit;flex-wrap:wrap;
  font:15px/1.5 ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;
}
header .brand{font-size:1.1rem;font-weight:600;letter-spacing:-.01em;color:inherit;text-decoration:none}
header nav{display:flex;align-items:center;gap:1rem;flex:1;flex-wrap:nowrap;min-width:0}
header nav a{color:inherit;text-decoration:none;opacity:.75}
header nav a:hover,header nav a.on{opacity:1}
header .servernav{flex:0 0 auto}
header .spacer{flex:1}
header .sep{color:#8886}
header .servername{
  font-size:1rem;font-weight:700;color:#d2a8ff;
  max-width:16rem;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;
}
header .pill{
  font-size:.72rem;padding:.15rem .5rem;border-radius:999px;border:1px solid #30363d;
  text-transform:uppercase;letter-spacing:.04em;
}
header .pill.software{color:#79c0ff;border-color:#1f6feb66}
header .pill.live{color:#3fb950;border-color:#238636}
header .pill.off{color:#d29922;border-color:#9e6a03}
header .pill.clone{color:#79c0ff;border-color:#1f6feb;background:#1f6feb1a}
header form{
  display:flex;align-items:center;gap:.5rem;
  padding:0;border:0;background:transparent;width:auto;max-width:none;margin:0;
}
header button,header .btn{
  padding:.45rem .9rem;border-radius:.4rem;border:1px solid #8886;
  background:transparent;color:inherit;cursor:pointer;font:inherit;text-decoration:none;
}
header button:hover,header .btn:hover{background:#8881}
@media (max-width:900px){header nav{flex-wrap:wrap}}
`

const serverChips = `{{define "serverChips"}}
  <span class="pill software" title="Software and Minecraft version">{{if .MCVersion}}{{.Base}} {{.MCVersion}}{{else}}{{.Base}}{{end}}</span>
  <span class="pill{{if eq .State "running"}} live{{else if eq .State "stopped"}} off{{end}}" id="server-state" title="Server state">{{if .State}}{{.State}}{{else}}unknown{{end}}</span>
  {{if .DevOf}}<span class="pill clone">clone</span>{{end}}
{{end}}`

func topbarPage(name, body string) *template.Template {
	body = strings.Replace(body, "</style>", topbarCSS+"</style>", 1)
	return template.Must(template.New(name).Parse(serverChips + body))
}
