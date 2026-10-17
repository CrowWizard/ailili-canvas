package service

import (
    "net/http/httptest"
    "testing"
)

func TestBrowserMediaOriginBoundary(t *testing.T) {
    for _, item := range []struct{name, site, origin, forwarded string; allowed bool}{
        {name:"native same origin",site:"same-origin",allowed:true},
        {name:"direct browser navigation",site:"none",allowed:true},
        {name:"authenticated CLI",allowed:true},
        {name:"cross site embed",site:"cross-site",allowed:false},
        {name:"same site different origin",site:"same-site",allowed:false},
        {name:"forged foreign Origin",site:"same-origin",origin:"http://other.test:18801",allowed:false},
        {name:"same host wrong port",origin:"http://canvas.test",allowed:false},
        {name:"proxy HTTPS source",origin:"https://canvas.test:18801",forwarded:"https",allowed:true},
        {name:"opaque origin",origin:"null",allowed:false},
    } {
        t.Run(item.name,func(t *testing.T){
            request:=httptest.NewRequest("GET","http://canvas.test:18801/api/files/object/content",nil)
            request.Header.Set("Sec-Fetch-Site",item.site)
            request.Header.Set("Origin",item.origin)
            request.Header.Set("X-Forwarded-Proto",item.forwarded)
            if got:=BrowserMediaRequestAllowed(request);got!=item.allowed{t.Fatalf("origin permission = %t, want %t",got,item.allowed)}
        })
    }
}
