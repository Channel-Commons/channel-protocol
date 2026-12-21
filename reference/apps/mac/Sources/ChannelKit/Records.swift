import Foundation

// The parts of the draft's records that a player needs. Unknown fields are ignored.

public struct Service: Decodable, Sendable, Equatable, Identifiable {
    public let name: String
    public let description: String
    public let address: String
    public let url: String
    public let owner: String?
    public let channels: [Channel]
    public let status: String?
    public var id: String { address }
    public var online: Bool { status == nil || status == "online" }
}

public struct Channel: Decodable, Sendable, Equatable {
    public let name: String
    public let description: String
    public let path: String
    public let delivery: String
    public let stream: String
    let on_wake: String?
    /// What to tell people about coming back when nobody was watching, or nil if
    /// the service promises nothing this app knows. The place is shared by everyone.
    public var afterABreak: String? {
        switch on_wake {
        case "resume": "After a break, continues where it stopped"
        case "skip_ahead": "After a break, skips ahead to where it would be"
        case "restart": "After a break, starts from the beginning"
        default: nil
        }
    }
    /// Whether this app can play it.
    public var plays: Bool { delivery == "broadcast" && ["video", "audio", "audiovideo"].contains(stream) }
}

/// Where a person stands with one right on a channel.
public enum Standing: String, Sendable {
    case owner, granted, pending, refused, withdrawn, expired
    case none // never asked
    public var allowed: Bool { self == .owner || self == .granted }
}

public struct Grant: Decodable, Sendable, Equatable {
    public let identity: String
    public let channel: String
    public let right: String
    public let status: String
}

public struct Operation: Decodable, Sendable, Equatable {
    public let name: String
    public let method: String
    public let path: String
    public let channel: String?
    public let right: String?
}

public struct Description: Decodable, Sendable {
    public struct Network: Decodable, Sendable {
        public let name: String
        public let identification: [String]?
    }
    public let network: Network
    public let service: Service
    public let operations: [Operation]
}

public struct Connection: Decodable, Sendable {
    public let url: String
    public let transport: String
    public let parts: [String]?
    public let state: String
}

public struct Video: Codable, Sendable, Equatable, Identifiable {
    public let video: String
    public let title: String
    public let seconds: Double
    public var id: String { video }
}

/// Something in the queue of a service that keeps one. It plays from the top and
/// begins again after the last.
public struct QueueEntry: Decodable, Sendable, Equatable, Identifiable {
    public let entry: String
    public let title: String
    public let source: String? // where it comes from, for people
    public let seconds: Double
    public let state: String? // ready, checking or failed
    public let problem: String?
    public var id: String { entry }
    public var ready: Bool { state == nil || state == "ready" }
}

extension QueueEntry {
    /// Its length, or why it does not play yet.
    public var note: String {
        switch state {
        case "checking": "Checking…"
        case "failed": problem ?? "Cannot be played"
        default: [clock(seconds), source == title ? nil : source].compactMap(\.self).joined(separator: " · ")
        }
    }
}

/// Hours, minutes and seconds.
public func clock(_ seconds: Double) -> String {
    let s = Int(seconds)
    return s >= 3600 ? String(format: "%d:%02d:%02d", s / 3600, s / 60 % 60, s % 60) : String(format: "%d:%02d", s / 60, s % 60)
}

/// What a player shows. `position` is where it is in the video at `media_time`
/// in the stream, so a viewer can tell what is on its own screen.
public struct PlayerStatus: Codable, Sendable, Equatable {
    public let state: String
    public let mode: String
    public let video: Video?
    public let position: Double
    public let timeline: String?
    public let media_time: Double?
    public let next: Video? // for a service that has a playlist
    public let queue: Int? // changes when the queue does
    public let starting: Bool? // the next one was chosen and is being fetched
    public var playing: Bool { mode == "playing" }

    /// Whether the viewer has reached this change. It takes a moment to arrive.
    public func reached(at shown: Double?) -> Bool {
        guard let shown, let media_time else { return state == "offline" }
        return shown >= media_time
    }

    /// Whether this is what the earlier status leads to, with no command between.
    public func continues(_ old: PlayerStatus) -> Bool {
        guard state == old.state, mode == old.mode, video == old.video, timeline == old.timeline else { return false }
        return abs(position - old.position(at: media_time)) < 0.5
    }

    /// Where the video is when the viewer shows a time of the stream.
    public func position(at shown: Double?) -> Double {
        guard playing, let shown, let media_time else { return position }
        return min(max(position + max(0, shown - media_time), 0), video?.seconds ?? .infinity)
    }
}

public struct Failure: Error, Decodable, Sendable, Equatable, LocalizedError {
    public let code: String
    public let message: String
    let supported: [String]? // the revisions of a service that refused ours
    public init(code: String, message: String) { (self.code, self.message, supported) = (code, message, nil) }
    public var errorDescription: String? { message }
}
