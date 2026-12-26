// Included by the pinned native agent-terminal main.rs (see build.sh).
fn batch(mut args: Value) -> Result<Value, String> {
    if let Some(tokens) = args["args"].as_array() {
        if tokens.len() != 1 { return Err("pass one JSON object".into()); }
        args = serde_json::from_str(tokens[0].as_str().ok_or("expected JSON")?)
            .map_err(|e| e.to_string())?;
    }
    let steps = args["steps"].as_array().ok_or("steps array required")?;
    if steps.is_empty() || steps.len() > 64 { return Err("expected 1..64 steps".into()); }
    let mut tool = Tool::default();
    let deadline = std::time::Instant::now() + Duration::from_secs(42);
    let mut results = Vec::new();
    for step in steps {
        if std::time::Instant::now() >= deadline { return Err("batch timeout".into()); }
        let mut v = step.clone();
        if !v.is_object() { return Err("expected action object".into()); }
        let action = v["action"].as_str().ok_or("missing action")?.to_owned();
        if v.get("id").is_none() { v["id"] = json!(1); }
        if action == "wait" {
            let text = v["text"].as_str().ok_or("wait requires text")?;
            let end = std::time::Instant::now() + Duration::from_millis(
                v["ms"].as_u64().unwrap_or(3000).min(10000));
            loop {
                let screen = tool.act(&json!({"action":"read","id":v["id"]}))?;
                if screen["text"].as_str().unwrap_or("").contains(text) { break; }
                if std::time::Instant::now() >= end {
                    return Err("screen text not found".into());
                }
                thread::sleep(Duration::from_millis(40));
            }
            results.push(json!({"matched":true}));
        } else if action == "sleep" {
            thread::sleep(Duration::from_millis(v["ms"].as_u64().unwrap_or(100).min(2000)));
        } else {
            results.push(tool.act(&v)?);
        }
    }
    Ok(json!(results))
}

fn main() {
    if std::env::args().nth(1).as_deref() != Some("--nexus-tool") {
        return native_main();
    }
    let reply = serde_json::from_reader::<_, Value>(io::stdin())
        .map_err(|e| e.to_string()).and_then(|v| batch(v["args"].clone()));
    match reply {
        Ok(results) => println!("{}", json!({"ok":true,"result":results})),
        Err(e) => println!("{}", json!({"ok":false,"error":e})),
    }
}
