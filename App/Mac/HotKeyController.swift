import AppKit
import Carbon.HIToolbox

/// One application hotkey. Register before releasing the old key so conflicts can roll back.
@MainActor
final class HotKeyController {
    private var handler: EventHandlerRef?
    private var registration: EventHotKeyRef?
    private var combination: String?
    private var id: UInt32 = 0
    var action: (() -> Void)?

    private static let keys: [String: UInt32] = [
        "A": 0, "S": 1, "D": 2, "F": 3, "H": 4, "G": 5, "Z": 6, "X": 7, "C": 8, "V": 9, "B": 11,
        "Q": 12, "W": 13, "E": 14, "R": 15, "Y": 16, "T": 17, "1": 18, "2": 19, "3": 20, "4": 21,
        "6": 22, "5": 23, "=": 24, "9": 25, "7": 26, "-": 27, "8": 28, "0": 29, "]": 30, "O": 31,
        "U": 32, "[": 33, "I": 34, "P": 35, "L": 37, "J": 38, "'": 39, "K": 40, ";": 41, "\\": 42,
        ",": 43, "/": 44, "N": 45, "M": 46, ".": 47, "Space": 49, "\u{60}": 50,
        "F1": 122, "F2": 120, "F3": 99, "F4": 118, "F5": 96, "F6": 97, "F7": 98, "F8": 100,
        "F9": 101, "F10": 109, "F11": 103, "F12": 111,
    ]

    func set(_ name: String?) -> Bool {
        guard name != combination else { return true }
        guard let name else {
            clear()
            return true
        }
        let parts = name.uppercased().split(separator: "+").map(String.init)
        guard let key = parts.last, let code = Self.keys[key == "SPACE" ? "Space" : key], parts.count >= 2 else { return false }
        var flags: UInt32 = 0
        for part in parts.dropLast() {
            switch part {
            case "CMD", "COMMAND": flags |= UInt32(cmdKey)
            case "SHIFT": flags |= UInt32(shiftKey)
            case "CTRL", "CONTROL": flags |= UInt32(controlKey)
            case "ALT", "OPTION", "OPT": flags |= UInt32(optionKey)
            default: return false
            }
        }
        if handler == nil {
            var type = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed))
            let result = InstallEventHandler(
                GetApplicationEventTarget(),
                { _, event, context in
                    guard let context, let event else { return OSStatus(eventNotHandledErr) }
                    var key = EventHotKeyID()
                    guard
                        GetEventParameter(
                            event, EventParamName(kEventParamDirectObject), EventParamType(typeEventHotKeyID),
                            nil, MemoryLayout<EventHotKeyID>.size, nil, &key) == noErr,
                        key.signature == 0x544f_4b49
                    else { return OSStatus(eventNotHandledErr) }
                    let owner = Unmanaged<HotKeyController>.fromOpaque(context).takeUnretainedValue()
                    MainActor.assumeIsolated { owner.action?() }
                    return noErr
                }, 1, &type, Unmanaged.passUnretained(self).toOpaque(), &handler)
            guard result == noErr else { return false }
        }
        id &+= 1
        var next: EventHotKeyRef?
        let keyID = EventHotKeyID(signature: 0x544f_4b49, id: id)
        guard RegisterEventHotKey(code, flags, keyID, GetApplicationEventTarget(), 0, &next) == noErr else { return false }
        if let registration { UnregisterEventHotKey(registration) }
        registration = next
        combination = name
        return true
    }

    func clear() {
        if let registration { UnregisterEventHotKey(registration) }
        if let handler { RemoveEventHandler(handler) }
        registration = nil
        handler = nil
        combination = nil
    }
}
