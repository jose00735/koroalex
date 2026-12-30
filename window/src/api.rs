//! Answers the interface. Every request says everything in its address, because Servo does not pass on a body.
use crate::{Event, HOME};
use http::{HeaderMap, HeaderValue, StatusCode, header::CONTENT_TYPE};
use servo::{WebResourceLoad, WebResourceResponse};
use std::cell::{Cell, RefCell};
use std::collections::HashMap;
use std::process::Command;
use winit::event_loop::EventLoopProxy;

pub struct Reply {
    status: StatusCode,
    kind: &'static str,
    body: Vec<u8>,
}

fn send(load: WebResourceLoad, reply: Reply) {
    let mut headers = HeaderMap::new();
    headers.insert(CONTENT_TYPE, HeaderValue::from_static(reply.kind));
    let url = load.request().url.clone().into_url();
    let mut i = load.intercept(WebResourceResponse::new(url).headers(headers).status_code(reply.status));
    i.send_body_data(reply.body);
    i.finish();
}

pub struct Api {
    proxy: EventLoopProxy<Event>,
    waiting: RefCell<HashMap<u64, WebResourceLoad>>,
    next: Cell<u64>,
}

impl Api {
    pub fn new(proxy: EventLoopProxy<Event>) -> Api {
        Api { proxy, waiting: RefCell::default(), next: Cell::default() }
    }
    pub fn handle(&self, load: WebResourceLoad) {
        let url = load.request().url.clone().into_url();
        if matches!(url.scheme(), "data" | "blob") {
            return; // made inside the page: Servo reads it itself
        }
        if !url.as_str().starts_with(HOME) {
            // The interface has no business on the network.
            return send(load, Reply { status: StatusCode::FORBIDDEN, kind: "text/plain", body: vec![] });
        }
        let path = url.path().trim_start_matches('/').to_string();
        let own: Option<(&'static str, &'static [u8])> = match path.as_str() {
            "" => Some(("text/html; charset=utf-8", include_bytes!("../ui/index.html"))),
            "style.css" => Some(("text/css; charset=utf-8", include_bytes!("../ui/style.css"))),
            "app.js" => Some(("text/javascript; charset=utf-8", include_bytes!("../ui/app.js"))),
            "400.ttf" => Some(("font/ttf", include_bytes!("../ui/fonts/Atkinson-400.ttf"))),
            "700.ttf" => Some(("font/ttf", include_bytes!("../ui/fonts/Atkinson-700.ttf"))),
            _ => None,
        };
        if let Some((kind, body)) = own {
            return send(load, Reply { status: StatusCode::OK, kind, body: body.into() });
        }
        let said = url.query_pairs().find(|(k, _)| k == "q").map(|(_, v)| v.into_owned()).unwrap_or_default();
        let id = self.next.replace(self.next.get() + 1);
        self.waiting.borrow_mut().insert(id, load);
        let proxy = self.proxy.clone();
        std::thread::spawn(move || {
            let reply = match answer(&path, &said) {
                Ok(body) => Reply { status: StatusCode::OK, kind: "text/plain; charset=utf-8", body },
                Err(e) => Reply { status: StatusCode::INTERNAL_SERVER_ERROR, kind: "text/plain; charset=utf-8", body: e.into_bytes() },
            };
            let _ = proxy.send_event(Event::Reply(id, reply));
        });
    }
    pub fn finish(&self, id: u64, reply: Reply) {
        if let Some(load) = self.waiting.borrow_mut().remove(&id) {
            send(load, reply);
        }
    }
}

fn run(program: &str, args: &[&str]) -> Result<Vec<u8>, String> {
    let out = Command::new(program).args(args).output().map_err(|e| format!("{program}: {e}"))?;
    if out.status.success() || !out.stdout.is_empty() { Ok(out.stdout) } else { Err(String::from_utf8_lossy(&out.stderr).trim().into()) }
}

/// The only things the page can ask for.
fn answer(what: &str, said: &str) -> Result<Vec<u8>, String> {
    match what {
        "state" => run("koroalex", &["estado"]),
        "order" => run("koroalex", &["di", "--", said]),
        "allow" => run("koroalex", &["permite"]),
        "block" => run("koroalex", &["bloquea"]),
        "forget" => run("koroalex", &["olvida"]),
        "start" => run("systemctl", &["--user", "enable", "--now", "koroalex"]),
        "restart" => run("systemctl", &["--user", "restart", "koroalex"]),
        "mark" => run("koroalex", &["paso", said]),
        "skill" => run("koroalex", &["skill", said]),
        // From the clipboard only a skill's id gets to the page.
        "paste" => {
            let held = run("busctl", &["--user", "call", "org.kde.klipper", "/klipper", "org.kde.klipper.klipper", "getClipboardContents"])?;
            let held = String::from_utf8_lossy(&held);
            let id = held.find("amzn1.ask.skill.").map(|i| held[i..].chars().take_while(|c| c.is_ascii_alphanumeric() || matches!(c, '.' | '-')).collect::<String>());
            id.map(String::into_bytes).ok_or_else(|| "Lo último que copiaste no es el id de una skill. Pulsa «Copy Skill ID» en la consola y vuelve.".into())
        }
        "copy" | "model" => {
            let text = if what == "model" { String::from_utf8_lossy(&run("koroalex", &["modelo"])?).into_owned() } else { said.into() };
            run("busctl", &["--user", "call", "org.kde.klipper", "/klipper", "org.kde.klipper.klipper", "setClipboardContents", "s", &text])
        }
        "settings" => run("koroalex", &["config"]).and_then(|f| open(String::from_utf8_lossy(&f).trim())),
        "console" => open("https://developer.amazon.com/alexa/console/ask"),
        _ => Err("?".into()),
    }
}

fn open(what: &str) -> Result<Vec<u8>, String> {
    let mut child = Command::new("xdg-open").arg(what).spawn().map_err(|e| e.to_string())?;
    std::thread::spawn(move || child.wait());
    Ok(vec![])
}
