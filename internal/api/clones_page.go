package api

import (
	"net/http"
	"strings"
)

type cloneRow struct {
	ID      string
	Name    string
	Tester  string
	State   string
	Port    int
	Created string
}

type clonesPage struct {
	BasePath       string
	Email          string
	ID             string
	Name           string
	Base           string
	MCVersion      string
	State          string
	DevOf          string
	SourceName     string
	Tester         string
	Created        string
	Port           int
	PendingPlugins bool
	PendingFiles   []string
	Proxy          bool
	CloneError     string
	Clones         []cloneRow
}

func (s *server) renderClonesPage(w http.ResponseWriter, r *http.Request) {
	principal, user, ok := s.pagePrincipal(w, r)
	if !ok {
		return
	}
	if s.opts.Services == nil || s.opts.Services.Servers == nil {
		http.Error(w, "the database is not configured", http.StatusNotImplemented)
		return
	}
	srv, err := s.opts.Services.Servers.Get(r.Context(), principal, r.PathValue("id"))
	if err != nil {
		status := http.StatusNotFound
		if strings.Contains(err.Error(), "forbidden") {
			status = http.StatusForbidden
		}
		http.Error(w, err.Error(), status)
		return
	}
	data := clonesPage{
		BasePath: s.base, Email: user.Email, ID: srv.ID, Name: srv.Name,
		Base: srv.Base, MCVersion: srv.MCVersion, State: srv.SummaryState, DevOf: srv.DevOf,
		Port: srv.Port, PendingPlugins: srv.PendingPlugins, PendingFiles: srv.PendingFiles,
		Proxy: srv.Base == "velocity",
	}
	if data.State == "" {
		data.State = srv.ObservedState
	}
	if len(srv.DevWhitelist) > 0 {
		data.Tester = strings.Join(srv.DevWhitelist, ", ")
	}
	if !srv.CreatedAt.IsZero() {
		data.Created = srv.CreatedAt.Format("2006-01-02 15:04")
	}
	if srv.DevOf != "" {
		data.SourceName = srv.DevOf
		if source, err := s.opts.Services.Servers.Get(r.Context(), principal, srv.DevOf); err == nil {
			data.SourceName = source.Name
		}
	} else if !data.Proxy && s.opts.Services.Dev != nil {
		clones, err := s.opts.Services.Dev.List(r.Context(), principal, srv.ID)
		if err != nil {
			data.CloneError = err.Error()
		} else {
			data.Clones = make([]cloneRow, 0, len(clones))
			for _, clone := range clones {
				state := clone.SummaryState
				if state == "" {
					state = clone.ObservedState
				}
				data.Clones = append(data.Clones, cloneRow{
					ID: clone.ID, Name: clone.Name, State: state, Port: clone.Port,
					Tester:  strings.Join(clone.DevWhitelist, ", "),
					Created: clone.CreatedAt.Format("2006-01-02 15:04"),
				})
			}
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = clonesTemplate.Execute(w, data)
}

var clonesTemplate = topbarPage("clones", `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Clones · {{.Name}} · DelphiMC</title>
<style>
 :root{color-scheme:dark}
 *{box-sizing:border-box}
 body{margin:0;background:#0d1117;color:#c9d1d9;font:14px/1.5 ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;min-height:100vh}
 header{display:flex;align-items:center;gap:.9rem;padding:.55rem .9rem;border-bottom:1px solid #21262d;background:#010409;flex-wrap:wrap}
 header a{color:#79c0ff;text-decoration:none}
 header .brand{color:#e6edf3;font-weight:600}
 header nav{display:flex;align-items:center;gap:.9rem;flex:0 1 auto;flex-wrap:nowrap}
 header nav a{color:#8b949e}
 header nav a:hover,header nav a.on{color:#e6edf3}
 header .servername{color:#e6edf3;font-size:.95rem;font-weight:600}
 header .btn, header button{background:#21262d;border:1px solid #30363d;border-radius:.35rem;color:#c9d1d9;padding:.28rem .6rem;font:inherit;cursor:pointer}
 header .btn:hover, header button:hover{background:#30363d}
 header .btn{text-decoration:none}
 header .spacer{flex:1}
 main{max-width:1100px;margin:0 auto;padding:1rem}
 .panel{border:1px solid #30363d;border-radius:.5rem;background:#161b22;padding:.9rem;margin-bottom:1rem}
 .panel h2{font-size:.95rem;margin:0 0 .55rem;color:#e6edf3}
 .panel p{margin:.35rem 0}
 .meta{color:#8b949e;font-size:.8rem}
 .pending{color:#79c0ff}
 .row{display:flex;gap:.5rem;flex-wrap:wrap;align-items:center}
 .check{color:#8b949e}
 table{width:100%;border-collapse:collapse}
 th,td{text-align:left;padding:.4rem .35rem;border-bottom:1px solid #21262d;vertical-align:top}
 th{color:#8b949e;font-size:.72rem;text-transform:uppercase;letter-spacing:.04em}
 td.name{color:#e6edf3}
 .actions{display:flex;gap:.35rem;flex-wrap:wrap}
 .btn{display:inline-block;background:#21262d;border:1px solid #30363d;border-radius:.35rem;color:#c9d1d9;padding:.28rem .55rem;text-decoration:none}
 .btn:hover{background:#30363d}
 button{background:#21262d;border:1px solid #30363d;border-radius:.35rem;color:#c9d1d9;padding:.28rem .55rem;font:inherit;cursor:pointer}
 button:hover{background:#30363d}
 button.primary{background:#1f6feb;border-color:#1f6feb;color:#fff}
 button.danger{color:#ff7b72}
 button:disabled{opacity:.45;cursor:default}
 input{background:#010409;border:1px solid #30363d;border-radius:.35rem;color:inherit;padding:.3rem .45rem;font:inherit;outline:none}
 input:focus{border-color:#388bfd}
 .hint{color:#6e7681;font-size:.75rem;margin:.5rem 0 0}
 .pill{font-size:.72rem;padding:.15rem .5rem;border-radius:999px;border:1px solid #30363d;text-transform:uppercase;letter-spacing:.04em;color:#8b949e}
 .pill.clone{color:#79c0ff;border-color:#1f6feb;background:#1f6feb1a}
 .promo-section{margin:.5rem 0}
 #promo-diff{margin-top:.5rem;max-height:26rem;overflow:auto}
 #promo-diff table{margin-top:.3rem}
 #promo-diff code{color:#79c0ff;font-size:.75rem}
 #clone-status{margin-top:.5rem;color:#8b949e;font-size:.8rem;word-break:break-word}
 #toast{position:fixed;right:1rem;bottom:1rem;max-width:34rem;background:#161b22;border:1px solid #30363d;border-radius:.4rem;padding:.55rem .7rem;color:#e6edf3;display:none;white-space:pre-wrap}
 #toast.err{border-color:#f85149;color:#ff7b72}
</style></head><body data-id="{{.ID}}" data-base="{{.BasePath}}" data-name="{{.Name}}">
<header>
  <a class="brand" href="{{.BasePath}}">DelphiMC</a>
  <nav class="servernav">
    <span class="servername" title="{{.Name}}">{{.Name}}</span>
    <a href="{{.BasePath}}servers/{{.ID}}">Console</a>
    <a href="{{.BasePath}}servers/{{.ID}}/files">Files</a>
    <a href="{{.BasePath}}servers/{{.ID}}/plugins">Plugins</a>
    {{if not .Proxy}}<a href="{{.BasePath}}servers/{{.ID}}/clones" class="on">Clones</a>{{end}}
  </nav>
  {{template "serverChips" .}}
  <span class="spacer"></span>
  <span class="meta">{{.Email}}</span>
  <form method="post" action="{{.BasePath}}logout"><button type="submit">Sign out</button></form>
</header>
<main>
 {{if .Proxy}}
 <section class="panel">
  <h2>Clones are not available for proxy servers</h2>
  <p class="meta">Create clones from a Paper or Purpur backend server instead. Proxy traffic is managed by the network itself.</p>
 </section>
 {{else if .DevOf}}
 <section class="panel">
  <h2>Clone of {{.SourceName}}</h2>
  <p class="meta">Changes made in this clone stay here until you promote them. <a href="{{.BasePath}}servers/{{.DevOf}}/clones">Open production clones</a>.</p>
  <p class="meta">Tester: {{if .Tester}}{{.Tester}}{{else}}—{{end}} · Port: {{.Port}} · Created: {{if .Created}}{{.Created}}{{else}}—{{end}}</p>
 </section>
 <section id="promotion" class="panel">
  <div class="row" style="justify-content:space-between">
   <h2>Changes to production</h2>
   <button id="promo-load">Review changes</button>
  </div>
  <p class="meta">Compare this clone with its production source. Selected plugins and config files are staged on production without restarting it.</p>
  <div id="promo-status" class="meta">Review changes to see the diff.</div>
  <div id="promo-diff"></div>
  <div class="row" style="margin-top:.5rem">
   <button id="promo-apply" class="primary" type="button" disabled>Promote selected</button>
  </div>
 </section>
 {{else}}
 <section class="panel">
  <h2>Clones</h2>
  <p>Clones are isolated copies of this server for testing plugin and configuration changes without touching production. Each clone gets its own port and whitelist, starts automatically, and stays until you delete it.</p>
  <p class="meta">Clones use 1 GB of memory and 1 CPU while present. They are never added to a proxy network.</p>
  {{if or .PendingPlugins .PendingFiles}}
  <p class="pending">Production has staged changes: {{if .PendingPlugins}}plugin set{{end}}{{if and .PendingPlugins .PendingFiles}} and {{end}}{{if .PendingFiles}}{{len .PendingFiles}} file(s){{end}}. New clones copy the current on-disk files, not the old loaded state.</p>
  {{end}}
 </section>
 <section class="panel">
  <h2>Current Clones</h2>
  {{if .CloneError}}<p class="meta">{{.CloneError}}</p>{{else if .Clones}}
  <table>
   <tr><th>Clone</th><th>Tester</th><th>State</th><th>Port</th><th>Created</th><th>Changes</th><th>Actions</th></tr>
   {{range .Clones}}
   <tr>
    <td class="name"><a href="{{$.BasePath}}servers/{{.ID}}/clones">{{.Name}}</a></td>
    <td>{{if .Tester}}{{.Tester}}{{else}}—{{end}}</td>
    <td>{{.State}}</td>
    <td>{{.Port}}</td>
    <td>{{.Created}}</td>
    <td><button type="button" data-review="{{.ID}}">Review changes</button></td>
    <td class="actions">
     <a class="btn" href="{{$.BasePath}}servers/{{.ID}}">Console</a>
     <a class="btn" href="{{$.BasePath}}servers/{{.ID}}/plugins">Plugins</a>
     <button class="danger" type="button" data-delete="{{.ID}}" data-name="{{.Name}}">Delete</button>
    </td>
   </tr>
   {{end}}
  </table>
  {{else}}<p class="meta">No active clones.</p>{{end}}
 </section>
 <section class="panel">
  <h2>Clone this Server</h2>
  <div class="row">
   <input id="clone-owner" style="flex:1;min-width:12rem" placeholder="Your Minecraft username" maxlength="32">
   <input id="clone-port" type="number" min="1024" max="65535" placeholder="Port (auto)" aria-label="Clone port (optional)" style="width:9rem">
   <label class="check"><input id="clone-fresh" type="checkbox"> fresh world</label>
   <button id="clone-create" class="primary" type="button">Create Clone</button>
  </div>
  <p class="hint">Leave the port blank to allocate one automatically, or set a fixed port if you need to whitelist it externally. A fresh world removes copied map directories and lets the server generate a new map from its current server.properties. The clone starts automatically with a whitelist containing only this Minecraft user and has no proxy network. Delete it when you are finished.</p>
  <div id="clone-status"></div>
 </section>
 {{end}}
</main>
<div id="toast"></div>
<script>
(function () {
  'use strict';
  var body = document.body;
  var id = body.dataset.id;
  var base = body.dataset.base || '/';
  var api = base + 'api/v1/servers/' + encodeURIComponent(id);
  var toastEl = document.getElementById('toast');

  function toast(text, err) {
    toastEl.textContent = text;
    toastEl.className = err ? 'err' : '';
    toastEl.style.display = 'block';
    window.clearTimeout(toastEl._timer);
    toastEl._timer = window.setTimeout(function () { toastEl.style.display = 'none'; }, 7000);
  }
  function request(path, opts) {
    return fetch(path, opts).then(function (res) {
      return res.text().then(function (text) {
        var data = null;
        if (text) { try { data = JSON.parse(text); } catch (e) { data = null; } }
        if (!res.ok) {
          throw new Error((data && (data.detail || data.code)) || (text || res.status + ' ' + res.statusText));
        }
        return data;
      });
    });
  }
  function cell(text, className) {
    var td = document.createElement('td');
    if (className) { td.className = className; }
    td.textContent = text == null ? '' : String(text);
    return td;
  }
  var create = document.getElementById('clone-create');
  if (create) {
    var owner = document.getElementById('clone-owner');
    var portEl = document.getElementById('clone-port');
    var fresh = document.getElementById('clone-fresh');
    var status = document.getElementById('clone-status');
    create.addEventListener('click', function () {
      var name = owner.value.trim();
      if (!name) { toast('Enter your Minecraft username', true); return; }
      var payload = {owner_username: name, fresh_world: fresh.checked};
      var rawPort = portEl.value.trim();
      if (rawPort) {
        var port = Number(rawPort);
        if (!Number.isInteger(port) || port < 1024 || port > 65535) {
          toast('Port must be between 1024 and 65535', true);
          return;
        }
        payload.port = port;
      }
      create.disabled = true;
      status.textContent = 'Cloning the current server files…';
      request(api + '/dev', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify(payload)
      }).then(function () {
        status.textContent = 'Clone created. Refreshing…';
        window.setTimeout(function () { window.location.reload(); }, 500);
      }).catch(function (err) {
        status.textContent = '';
        toast(err.message, true);
        create.disabled = false;
      });
    });
  }

  Array.prototype.forEach.call(document.querySelectorAll('button[data-review]'), function (btn) {
    btn.addEventListener('click', function () {
      var cloneID = btn.getAttribute('data-review');
      var td = btn.parentNode;
      btn.disabled = true;
      td.textContent = 'Checking…';
      request(base + 'api/v1/servers/' + encodeURIComponent(cloneID) + '/promotion').then(function (preview) {
        var plugins = (preview.plugins || []).length;
        var files = (preview.files || []).length;
        var parts = [];
        if (plugins) { parts.push(plugins + ' plugin' + (plugins === 1 ? '' : 's')); }
        if (files) { parts.push(files + ' file' + (files === 1 ? '' : 's')); }
        td.textContent = parts.length ? parts.join(' · ') : 'No differences';
      }).catch(function (err) {
        td.textContent = '';
        var message = document.createElement('span');
        message.className = 'meta';
        message.textContent = err.message;
        td.appendChild(message);
      });
    });
  });

  Array.prototype.forEach.call(document.querySelectorAll('button[data-delete]'), function (btn) {
    btn.addEventListener('click', function () {
      var cloneID = btn.getAttribute('data-delete');
      var name = btn.getAttribute('data-name') || cloneID;
      if (!window.confirm('Delete clone "' + name + '"? It will stop and its files will be removed.')) { return; }
      var row = btn.closest('tr');
      btn.disabled = true;
      request(base + 'api/v1/servers/' + encodeURIComponent(cloneID) + '?confirm=' + encodeURIComponent(name), {method: 'DELETE'}).then(function () {
        if (row) { row.remove(); }
        toast('Clone deleted');
      }).catch(function (err) {
        btn.disabled = false;
        toast(err.message, true);
      });
    });
  });

  var promotion = null;
  var promoLoad = document.getElementById('promo-load');
  var promoApply = document.getElementById('promo-apply');
  var promoStatus = document.getElementById('promo-status');
  var promoDiff = document.getElementById('promo-diff');

  function renderPromotion(preview) {
    promotion = preview;
    promoDiff.textContent = '';
    var hasPlugins = preview.plugins && preview.plugins.length > 0;
    var hasFiles = preview.files && preview.files.length > 0;
    if (!hasPlugins && !hasFiles) {
      promoStatus.textContent = 'No plugin or config differences.';
      promoApply.disabled = true;
      return;
    }
    promoStatus.textContent = 'Target: ' + preview.target_name + '. Select what to stage.';
    if (hasPlugins) {
      var pluginBox = document.createElement('div');
      pluginBox.className = 'promo-section';
      var pluginLabel = document.createElement('label');
      pluginLabel.className = 'check';
      var pluginCheck = document.createElement('input');
      pluginCheck.type = 'checkbox';
      pluginCheck.id = 'promo-plugins';
      pluginCheck.checked = true;
      pluginLabel.appendChild(pluginCheck);
      pluginLabel.appendChild(document.createTextNode(' Plugin set (' + preview.plugins.length + ' change(s))'));
      pluginBox.appendChild(pluginLabel);
      var table = document.createElement('table');
      preview.plugins.forEach(function (change) {
        var tr = document.createElement('tr');
        tr.appendChild(cell(change.project, 'name'));
        tr.appendChild(cell(change.change));
        tr.appendChild(cell(change.current || '—'));
        tr.appendChild(cell(change.next || '—'));
        table.appendChild(tr);
      });
      pluginBox.appendChild(table);
      promoDiff.appendChild(pluginBox);
    }
    if (hasFiles) {
      var fileBox = document.createElement('div');
      fileBox.className = 'promo-section';
      var title = document.createElement('div');
      title.className = 'meta';
      title.textContent = 'Config files';
      fileBox.appendChild(title);
      preview.files.forEach(function (file) {
        var label = document.createElement('label');
        label.className = 'check';
        label.style.display = 'flex';
        label.style.margin = '.15rem 0';
        var check = document.createElement('input');
        check.type = 'checkbox';
        check.checked = true;
        check.setAttribute('data-promo-file', file.path);
        label.appendChild(check);
        var code = document.createElement('code');
        code.textContent = file.path;
        label.appendChild(code);
        var status = document.createElement('span');
        status.className = 'meta';
        status.textContent = ' ' + file.status;
        label.appendChild(status);
        fileBox.appendChild(label);
        if (file.diff) {
          var details = document.createElement('details');
          details.style.margin = '0 0 .35rem 1.3rem';
          var summary = document.createElement('summary');
          summary.className = 'meta';
          summary.textContent = 'View diff';
          details.appendChild(summary);
          var pre = document.createElement('pre');
          pre.textContent = file.diff;
          pre.style.whiteSpace = 'pre-wrap';
          pre.style.maxHeight = '18rem';
          pre.style.overflow = 'auto';
          pre.style.fontSize = '.72rem';
          pre.style.margin = '.25rem 0 0';
          details.appendChild(pre);
          fileBox.appendChild(details);
        }
      });
      promoDiff.appendChild(fileBox);
    }
    promoApply.disabled = false;
  }

  function loadPromotion() {
    if (!promoLoad) { return; }
    promoLoad.disabled = true;
    promoStatus.textContent = 'Comparing clone and production…';
    request(api + '/promotion').then(function (preview) {
      renderPromotion(preview);
    }).catch(function (err) {
      promoStatus.textContent = err.message;
    }).finally(function () { promoLoad.disabled = false; });
  }

  function applyPromotion() {
    if (!promotion) { return; }
    var files = Array.prototype.map.call(
      promoDiff.querySelectorAll('input[data-promo-file]:checked'),
      function (el) { return el.getAttribute('data-promo-file'); }
    );
    var pluginCheck = document.getElementById('promo-plugins');
    var plugins = !!(pluginCheck && pluginCheck.checked);
    if (!plugins && files.length === 0) {
      toast('Select at least one change to promote', true);
      return;
    }
    promoApply.disabled = true;
    request(api + '/promotion', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({plugins: plugins, files: files})
    }).then(function (result) {
      promoStatus.textContent = 'Staged ' + result.plugins + ' plugin change(s) and ' + result.files + ' file(s). Restart production to deploy.';
      var link = document.createElement('a');
      link.href = base + 'servers/' + encodeURIComponent(promotion.target_id);
      link.textContent = ' Open production console';
      promoStatus.appendChild(link);
      toast('Changes staged on production; restart it when ready');
    }).catch(function (err) {
      toast(err.message, true);
    }).finally(function () { promoApply.disabled = false; });
  }

  if (promoLoad) {
    promoLoad.addEventListener('click', loadPromotion);
    promoApply.addEventListener('click', applyPromotion);
    loadPromotion();
  }
})();
</script></body></html>
`)
