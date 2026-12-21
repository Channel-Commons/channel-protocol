import Foundation
import Observation

/// Watches one channel, and controls it where the service allows that.
@MainActor @Observable
public final class Watcher {
    public enum State: Equatable, Sendable {
        case connecting, live, offline
        case interrupted(String) // it tries again by itself
        case refused(Failure)
    }

    public let service: Service
    public let channel: Channel
    public private(set) var state = State.connecting
    public private(set) var status: PlayerStatus?
    public private(set) var videos: [Video] = []
    /// What plays, in order, if the service has a queue. The current one has the
    /// id of the status's video.
    public private(set) var queue: [QueueEntry] = []
    public private(set) var time: Double?
    /// Operations of the service on this channel that this person may use.
    public private(set) var controls: Set<String> = []
    public private(set) var problem: String?
    /// Whether this person may watch. Known once a request was refused.
    public private(set) var standing: Standing?
    public var asked: Bool { standing == .pending }
    @ObservationIgnored public let screen = Screen()
    /// Receives a line for each change and measurement.
    @ObservationIgnored public var log: ((String) -> Void)?

    @ObservationIgnored private let client: Client
    @ObservationIgnored private var tasks: [Task<Void, Never>] = []
    @ObservationIgnored private var receiving: Task<Void, Error>?
    @ObservationIgnored private var commanding: Task<Void, Never>?
    @ObservationIgnored private var following: Task<Void, Error>?
    @ObservationIgnored private var heard = ContinuousClock.now
    @ObservationIgnored private var awaited: ContinuousClock.Instant?

    public init(_ client: Client, _ service: Service, _ channel: Channel) {
        (self.client, self.service, self.channel) = (client, service, channel)
    }

    public func start() {
        guard tasks.isEmpty else { return }
        tasks = [Task { await watch() }, Task { await follow() }, Task { await tick() }]
    }

    public func stop() {
        tasks.forEach { $0.cancel() }
        receiving?.cancel()
        following?.cancel()
        tasks = []
        screen.reset(clear: true)
    }

    public func retry() {
        stop()
        state = .connecting
        start()
    }

    // MARK: The stream

    private struct Place: Encodable, Sendable { let channel: String }

    private func watch() async {
        var wait = 1.0, lost = false
        while !Task.isCancelled {
            do {
                let c: Connection = try await client.call(service, "connect", Place(channel: channel.path))
                guard c.transport == "http-fmp4" else {
                    throw Failure(code: "invalid_request", message: "This app cannot play \(c.transport)")
                }
                if c.state == "offline" { set(.offline) } else if state != .live { set(.connecting) }
                let bytes = try await client.open(service, c.url)
                heard = .now
                if lost { following?.cancel() } // its connection may be dead too, without any sign
                lost = false
                let task = Task { try await receive(bytes) }
                receiving = task
                try await withTaskCancellationHandler { try await task.value } onCancel: { task.cancel() }
                if state == .live { // a channel that goes offline ends its stream, so ask again before calling it lost
                    wait = 1
                    screen.reset(clear: false)
                    try? await Task.sleep(for: .milliseconds(200))
                    continue
                }
                if state != .offline { set(.interrupted("The stream ended")) }
            } catch is CancellationError {
                if Task.isCancelled { return }
                if state == .offline { // it may only have been a quiet connection
                    lost = true
                    screen.reset(clear: false)
                    try? await Task.sleep(for: .milliseconds(200))
                    continue
                }
                if state == .live { wait = 1 }
                set(.interrupted("Nothing arrives"))
            } catch {
                if Task.isCancelled { return }
                let f = error as? Failure ?? Failure(code: "unavailable", message: error.localizedDescription)
                if ["access_denied", "not_found", "invalid_request", "unsupported_revision"].contains(f.code) {
                    screen.reset(clear: true)
                    set(.refused(f))
                    guard f.code == "access_denied" else { return }
                    await admission()
                    if Task.isCancelled { return }
                    set(.connecting)
                    continue
                }
                if f.code == "unauthenticated" { await client.forget(service) }
                if state == .live { wait = 1 }
                set(.interrupted(f.message))
            }
            lost = true
            try? await Task.sleep(for: .seconds(wait))
            wait = min(wait * 2, 15)
            screen.reset(clear: false)
        }
    }

    /// Waits until the owner lets this person in.
    private func admission() async {
        var early = true // a right that is there at once did not help, so wait before trying again
        while !Task.isCancelled {
            let now = try? await client.standing(service, channel)
            standing = now ?? standing
            if now?.allowed == true, !early { return }
            early = false
            try? await Task.sleep(for: .seconds(2))
        }
    }

    private func receive(_ bytes: AsyncThrowingStream<Data, Error>) async throws {
        var reader = FragmentReader()
        for try await data in bytes {
            for fragment in try reader.add(data) {
                heard = .now
                screen.add(fragment)
                set(.live)
            }
        }
        try Task.checkCancellation()
    }

    /// Notices silence, which means offline or a lost connection.
    private func tick() async {
        var asking = false, count = 0
        while !Task.isCancelled {
            try? await Task.sleep(for: .milliseconds(50))
            screen.check()
            count += 1
            if count % 4 == 0 { time = screen.time }
            if let since = awaited, let status, status.reached(at: screen.time) {
                log?(String(format: "picture followed after %.2f s", seconds(since)))
                awaited = nil
            }
            if count % 200 == 0 {
                log?(String(format: "state %@ time %.1f ahead %.2f stalls %d", "\(state)", screen.time ?? -1, screen.ahead, screen.stalls))
            }
            if screen.broken, state == .live { receiving?.cancel() }
            let quiet = seconds(heard)
            if state == .offline {
                // A working connection brings the picture when the channel is
                // live, and wakes it unless someone stopped it. Otherwise the
                // connection may be dead, so make a new one now and then.
                let expected = status.map { $0.state == "live" || $0.mode != "stopped" } ?? false
                if quiet > (expected ? 5 : 60) {
                    heard = .now
                    receiving?.cancel()
                }
            }
            guard state == .live else { continue }
            if quiet > 2, status?.state == "offline" {
                set(.offline)
            } else if quiet > 10 {
                receiving?.cancel()
            } else if quiet > 4, !asking {
                asking = true
                let c: Connection? = try? await client.call(service, "connect", Place(channel: channel.path))
                if c?.state == "offline" { set(.offline) }
                asking = false
            }
        }
    }

    private func seconds(_ since: ContinuousClock.Instant) -> Double {
        let d = ContinuousClock.now - since
        return Double(d.components.seconds) + Double(d.components.attoseconds) / 1e18
    }

    private func set(_ new: State) {
        guard state != new else { return }
        state = new
        log?("\(new)")
    }

    // MARK: Control

    /// Keeps the status current. A text channel of the same service may
    /// announce changes.
    private func follow() async {
        while !Task.isCancelled {
            let task = Task { try await subscribe() }
            following = task
            do {
                try await withTaskCancellationHandler { try await task.value } onCancel: { task.cancel() }
                if controls.isEmpty { return }
            } catch is CancellationError {
                continue
            } catch {
                let f = error as? Failure
                if f?.code != "access_denied" { problem = problem ?? f?.message } // the state says so already
            }
            try? await Task.sleep(for: .seconds(2))
        }
    }

    private func subscribe() async throws {
        let d = try await client.describe(service.url, again: true)
        let mine = d.operations.filter { $0.channel == channel.path }
        let writes = mine.contains { $0.right == "write" }
        let may = writes ? try await client.standing(service, channel, "write").allowed : false
        controls = Set(mine.filter { $0.right != "write" || may }.map(\.name))
        guard controls.contains("player_status") else {
            controls = []
            return
        }
        note(try await client.call(service, "player_status", Empty()))
        await list()
        await readQueue()
        let texts = d.service.channels.filter { $0.stream == "text" && $0.delivery == "broadcast" }
        try await withThrowingTaskGroup(of: Void.self) { group in
            for text in texts { group.addTask { try await self.listen(text) } }
            group.addTask { try await self.compare(every: texts.isEmpty ? 3 : 10) }
            try await group.next() // when one ends, start all again
            group.cancelAll()
        }
    }

    /// Asks now and then, because a connection can die without any sign.
    private func compare(every seconds: Int) async throws {
        while true {
            try await Task.sleep(for: .seconds(seconds))
            let now: PlayerStatus = try await client.call(service, "player_status", Empty())
            guard let status, !now.continues(status) else { continue }
            log?("a change was not announced")
            note(now)
            return
        }
    }

    private func listen(_ text: Channel) async throws {
        let c: Connection = try await client.call(service, "connect", Place(channel: text.path))
        var reader = EventReader()
        for try await data in try await client.open(service, c.url) {
            for item in reader.add(data) {
                if let content = item.content, let new = try? JSONDecoder().decode(PlayerStatus.self, from: Data(content.utf8)) { note(new) }
            }
        }
    }

    private func note(_ new: PlayerStatus) {
        guard new != status else { return }
        if new.mode != status?.mode || new.video != status?.video { log?("\(new.mode) \(new.video?.title ?? "")") }
        let changed = new.queue != status?.queue
        status = new
        problem = nil
        if changed { Task { await readQueue() } }
        if new.state == "live" { awaited = .now }
    }

    public func list() async {
        struct Found: Decodable, Sendable { let videos: [Video] }
        if controls.contains("list_videos"), let found: Found = try? await client.call(service, "list_videos", Empty()) { videos = found.videos }
    }

    private func readQueue() async {
        struct Found: Decodable, Sendable { let entries: [QueueEntry] }
        guard controls.contains("show_queue") else { queue = []; return }
        if let found: Found = try? await client.call(service, "show_queue", Empty()) { queue = found.entries }
    }

    private struct Chosen: Encodable, Sendable { let entry: String }

    /// Plays something from the queue now, for everyone.
    public func play(_ entry: QueueEntry) { command("play_entry", Chosen(entry: entry.entry)) }
    public func remove(_ entry: QueueEntry) { command("remove_from_queue", Chosen(entry: entry.entry)) }

    private struct Play: Encodable, Sendable { var video: String?; var position: Double? }

    public func play(_ video: Video? = nil) { command("play", Play(video: video?.video)) }
    public func pause() { command("pause", Empty()) }
    public func end() { command("stop", Empty()) }
    public func skip() { command("skip", Empty()) }
    public func seek(_ position: Double) {
        let last = status?.video?.seconds ?? position
        command("seek", Play(position: min(max(position, 0), last)))
    }
    /// Where the video is on this screen, or will be once the picture follows.
    public var position: Double { status?.position(at: time) ?? 0 }

    private func command<In: Encodable & Sendable>(_ name: String, _ input: In) {
        let before = commanding
        commanding = Task {
            await before?.value // keep the order in which they were given
            do { note(try await client.call(service, name, input)) }
            catch { problem = (error as? Failure)?.message ?? error.localizedDescription }
        }
    }

    /// Asks the owner to let this person watch. It starts by itself once they do.
    public func ask() {
        Task {
            do {
                standing = try await client.ask(service, channel)
                problem = nil
                if standing?.allowed == true { retry() }
            } catch { problem = (error as? Failure)?.message ?? error.localizedDescription }
        }
    }
}
