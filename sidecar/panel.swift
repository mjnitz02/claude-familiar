// A floating, transparent, always-on-top window that shows the sidecar page.
//
//   panel <url> <server-pid>
//
// No app bundle, Dock icon or menu bar. Drag the avatar anywhere to move it; clicks on
// the transparent area around her go to the window underneath. Right-click for Avatar
// (the image set: female or male), Outfit, Size and Close; all of them are remembered. It quits by itself once the
// server process is gone. avatar.sh builds and launches it.
import AppKit
import WebKit

let args = CommandLine.arguments
guard args.count >= 3, URL(string: args[1]) != nil, pid_t(args[2]) != nil else {
    FileHandle.standardError.write(Data("usage: panel <url> <server-pid>\n".utf8))
    exit(2)
}
let base = URL(string: args[1])!, serverPID = pid_t(args[2])!

let defaults = UserDefaults.standard
let sizes: [(name: String, width: CGFloat)] = [("Small", 240), ("Medium", 320), ("Large", 448)]
var width = CGFloat(defaults.object(forKey: "width") as? Double ?? 320)
var set = defaults.string(forKey: "set") ?? "female"
var outfit = defaults.string(forKey: "outfit") ?? "default"
var sets: [String: [String]] = [:] // set -> outfits, from /manifest; the menus show whatever exists

func heightFor(_ w: CGFloat) -> CGFloat { (w * 1184 / 896).rounded() } // the images' aspect ratio

func pageURL() -> URL {
    var c = URLComponents(url: base, resolvingAgainstBaseURL: false)!
    c.queryItems = [URLQueryItem(name: "set", value: set), URLQueryItem(name: "outfit", value: outfit)]
    return c.url!
}

/// Where the current image is solid, as sent by the page: row-major, top row first.
var mask: (w: Int, h: Int, bits: [UInt8])? = nil

final class HitboxHandler: NSObject, WKScriptMessageHandler {
    func userContentController(_ c: WKUserContentController, didReceive message: WKScriptMessage) {
        guard let m = message.body as? [String: Any], let w = m["w"] as? Int, let h = m["h"] as? Int,
              let bits = m["bits"] as? String, bits.utf8.count == w * h else { return }
        mask = (w, h, Array(bits.utf8))
    }
}

/// Sits over the web view and takes every click that reaches the window: drag moves
/// it, right-click opens the menu. The page has nothing to click, so nothing is lost.
final class DragView: NSView {
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }
    override func mouseDown(with event: NSEvent) { window?.performDrag(with: event) }

    override func menu(for event: NSEvent) -> NSMenu? {
        let menu = NSMenu()
        if sets.count > 1 {
            menu.addItem(withTitle: "Avatar", action: nil, keyEquivalent: "").submenu =
                choices(sets.keys.sorted(), current: set, action: #selector(pickSet(_:)))
        }
        if let outfits = sets[set], !outfits.isEmpty {
            menu.addItem(withTitle: "Outfit", action: nil, keyEquivalent: "").submenu =
                choices(outfits, current: outfit, action: #selector(pickOutfit(_:)))
        }
        let sub = NSMenu()
        for s in sizes {
            let item = sub.addItem(withTitle: s.name, action: #selector(pickSize(_:)), keyEquivalent: "")
            item.target = self
            item.representedObject = s.width
            item.state = s.width == width ? .on : .off
        }
        menu.addItem(withTitle: "Size", action: nil, keyEquivalent: "").submenu = sub
        menu.addItem(.separator())
        menu.addItem(withTitle: "Close avatar", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "")
        return menu
    }

    func choices(_ names: [String], current: String, action: Selector) -> NSMenu {
        let sub = NSMenu()
        for name in names {
            let item = sub.addItem(withTitle: name.capitalized, action: action, keyEquivalent: "")
            item.target = self
            item.representedObject = name
            item.state = name == current ? .on : .off
        }
        return sub
    }

    @objc func pickSet(_ item: NSMenuItem) {
        guard let name = item.representedObject as? String, name != set else { return }
        set = name
        defaults.set(name, forKey: "set")
        web.load(URLRequest(url: pageURL()))
    }

    @objc func pickOutfit(_ item: NSMenuItem) {
        guard let name = item.representedObject as? String, name != outfit else { return }
        outfit = name
        defaults.set(name, forKey: "outfit")
        web.load(URLRequest(url: pageURL()))
    }

    /// Resizes keeping the bottom-right corner where it is: she stands on the bottom edge.
    @objc func pickSize(_ item: NSMenuItem) {
        guard let w = item.representedObject as? CGFloat, w != width, let win = window else { return }
        width = w
        defaults.set(Double(w), forKey: "width")
        let old = win.frame
        win.setFrame(NSRect(x: old.maxX - w, y: old.minY, width: w, height: heightFor(w)), display: true)
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.accessory)

let visible = NSScreen.main?.visibleFrame ?? NSRect(x: 0, y: 0, width: 1440, height: 900)
let frame = NSRect(x: visible.maxX - width - 20, y: visible.minY + 20, width: width, height: heightFor(width))

let panel = NSPanel(contentRect: frame, styleMask: [.borderless, .nonactivatingPanel],
                    backing: .buffered, defer: false)
panel.isOpaque = false
panel.backgroundColor = .clear
panel.hasShadow = false
panel.level = .floating
panel.hidesOnDeactivate = false
panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
// Restores the last position. The panel isn't resizable, so AppKit keeps the size
// passed in and anchors the saved top edge; pickSize saves the frame it sets.
panel.setFrameAutosaveName("claude-sidecar-panel")

let config = WKWebViewConfiguration()
config.userContentController.add(HitboxHandler(), name: "hitbox")
let bounds = NSRect(origin: .zero, size: frame.size)
let web = WKWebView(frame: bounds, configuration: config)
web.setValue(false, forKey: "drawsBackground") // let the transparent page show the desktop
web.autoresizingMask = [.width, .height]
web.load(URLRequest(url: pageURL()))

let drag = DragView(frame: bounds)
drag.autoresizingMask = [.width, .height]

let content = NSView(frame: bounds)
content.addSubview(web)
content.addSubview(drag)
panel.contentView = content
panel.orderFrontRegardless()

URLSession.shared.dataTask(with: base.appendingPathComponent("manifest")) { data, _, _ in
    guard let data, let m = try? JSONSerialization.jsonObject(with: data) as? [String: [String: Any]] else { return }
    DispatchQueue.main.async { sets = m.mapValues { $0.keys.sorted() } }
}.resume()

// Click-through. A window either takes all clicks or none, so follow the cursor and
// ignore clicks while it is over a transparent cell of the mask. Polled, because an
// ignoring window gets no mouse events to tell it the cursor came back. Until the
// first mask arrives the whole window takes clicks, as before.
Timer.scheduledTimer(withTimeInterval: 0.05, repeats: true) { _ in
    let p = NSEvent.mouseLocation, f = panel.frame
    guard f.contains(p), let m = mask else { return }
    let cx = min(m.w - 1, Int((p.x - f.minX) / f.width * CGFloat(m.w)))
    let cy = min(m.h - 1, Int((f.maxY - p.y) / f.height * CGFloat(m.h)))
    let solid = m.bits[cy * m.w + cx] == UInt8(ascii: "1")
    if panel.ignoresMouseEvents == solid { panel.ignoresMouseEvents = !solid }
}

// The server owns the session lifecycle; when it exits, so does the window.
Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { _ in
    if kill(serverPID, 0) != 0 && errno == ESRCH {
        exit(0)
    }
}

app.run()
