import XCTest

@testable import ChannelKit

/// Runs against a real network and player that the test starts, stops and
/// restarts. Set CHANNEL_BIN to a directory with the Go programs, built with
/// `go build -o DIR ./cmd/...`. Without it, or without ffmpeg, it is skipped.
@MainActor
final class WatcherTests: XCTestCase {
    private var running: [Process] = []
    private var home = URL(fileURLWithPath: "/")

    override func tearDown() async throws { stopAll() }
    private func stopAll() { running.forEach { $0.interrupt(); $0.waitUntilExit() }; running = [] }

    @discardableResult
    private func run(_ program: String, _ arguments: [String], wait: Bool = false) throws -> Process {
        let p = Process()
        p.executableURL = program.hasPrefix("/") ? URL(fileURLWithPath: program) : URL(fileURLWithPath: ProcessInfo.processInfo.environment["CHANNEL_BIN"]!).appending(path: program)
        p.arguments = arguments
        p.currentDirectoryURL = home
        p.standardOutput = FileHandle.nullDevice
        p.standardError = FileHandle.nullDevice
        try p.run()
        if wait { p.waitUntilExit() } else { running.append(p) }
        return p
    }

    private func until(_ what: String, _ seconds: Double = 12, _ check: () -> Bool) async throws {
        let end = Date.now + seconds
        while !check() {
            if Date.now > end { return XCTFail("\(what) did not happen"); }
            try await Task.sleep(for: .milliseconds(50))
        }
    }

    func testWatchesThroughChangesAndRestarts() async throws {
        let ffmpeg = ["/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg"].first { FileManager.default.isExecutableFile(atPath: $0) }
        guard ProcessInfo.processInfo.environment["CHANNEL_BIN"] != nil, let ffmpeg else { throw XCTSkip("CHANNEL_BIN is not set") }
        home = FileManager.default.temporaryDirectory.appending(path: "channel-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: home.appending(path: "videos"), withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: home) }
        for (name, size) in [("a", "640x360"), ("b", "320x240")] {
            try run(ffmpeg, ["-v", "error", "-f", "lavfi", "-i", "testsrc2=s=\(size):r=30:d=60", "-f", "lavfi", "-i", "sine=d=60", "-c:v", "libx264",
                "-preset", "ultrafast", "-c:a", "aac", "videos/\(name).mp4"], wait: true)
        }
        try Data(#"{"people":[{"id":"ana","local":true}]}"#.utf8).write(to: home.appending(path: "network.json"))
        try Data("""
            {"name":"cinema","description":"Test","owner":"ana","sources":{"p":{"folder":"\(home.path)/videos"}},"channels":[
             {"name":"Film","description":"Film","path":"/film","delivery":"broadcast","stream":"audiovideo","source":"p","on_wake":"resume"},
             {"name":"Status","description":"Status","path":"/status","delivery":"broadcast","stream":"text","source":"p"}]}
            """.utf8).write(to: home.appending(path: "cinema.json"))
        let network = "http://127.0.0.1:8730", place = "http://127.0.0.1:8731"
        func startNetwork() throws { try run("channel-network", ["-local", "127.0.0.1:8730", "-config", "network.json", "-state", "n"]) }
        func startService() throws { try run("channel-service", ["-local", "127.0.0.1:8731", "-config", "cinema.json", "-network", network, "-state", "s"]) }
        try startNetwork()
        try await Task.sleep(for: .seconds(1))
        try startService()
        try await Task.sleep(for: .seconds(2))
        XCTAssertEqual(try run("channel", ["-home", "h", "join", "-network", network], wait: true).terminationStatus, 0)
        XCTAssertEqual(try run("channel", ["-home", "h", "service", "register", place], wait: true).terminationStatus, 0)

        let client = Client(entry: URL(string: network)!)
        let service = try await client.services().first { $0.name == "cinema" }!
        XCTAssertEqual(service.channels.first?.afterABreak, "After a break, continues where it stopped")
        let watcher = Watcher(client, service, service.channels.first { $0.plays }!)
        var lines: [String] = []
        watcher.log = { lines.append($0) }
        watcher.screen.muted = true
        watcher.start()
        defer { watcher.stop() }
        try await until("offline") { watcher.state == .offline && watcher.videos.count == 2 }
        lines = [] // the service may still have been waiting for its registration
        watcher.play(watcher.videos[0])
        try await until("live") { watcher.state == .live && watcher.status?.reached(at: watcher.time) == true }
        watcher.play(watcher.videos[1])
        watcher.seek(30)
        try await until("the second video") { watcher.status?.video?.title == "b" && watcher.position > 30.5 }
        watcher.pause()
        try await until("the pause") { watcher.status?.playing == false && watcher.status?.reached(at: watcher.time) == true }
        XCTAssertEqual(watcher.position, 31, accuracy: 3)
        watcher.end()
        try await until("offline again") { watcher.state == .offline }
        watcher.play()
        try await until("live again") { watcher.state == .live && watcher.position > 31 }
        XCTAssertFalse(lines.contains { $0.hasPrefix("interrupted") }, "\(lines)")

        stopAll()
        try await until("the interruption") { if case .interrupted = watcher.state { true } else { false } }
        try startNetwork()
        try startService()
        try await until("live after a restart", 30) { watcher.state == .live && watcher.time != nil }
        watcher.pause()
        try await until("control after a restart") { watcher.status?.playing == false }
        XCTAssertNil(watcher.problem)
    }

    /// Ana is new. The service belongs to bo, who has a key.
    func testAFirstVisit() async throws {
        let ffmpeg = ["/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg"].first { FileManager.default.isExecutableFile(atPath: $0) }
        guard ProcessInfo.processInfo.environment["CHANNEL_BIN"] != nil, let ffmpeg else { throw XCTSkip("CHANNEL_BIN is not set") }
        home = FileManager.default.temporaryDirectory.appending(path: "channel-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: home.appending(path: "videos"), withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: home) }
        try run(ffmpeg, ["-v", "error", "-f", "lavfi", "-i", "testsrc2=s=320x240:r=30:d=60", "-c:v", "libx264", "-preset", "ultrafast", "videos/a.mp4"], wait: true)
        try Data(#"{"keys":true,"people":[{"id":"ana","local":true}]}"#.utf8).write(to: home.appending(path: "network.json"))
        try Data("""
            {"name":"cinema","description":"Films","owner":"bo","sources":{"p":{"folder":"\(home.path)/videos"}},"channels":[
             {"name":"Film","description":"Film","path":"/film","delivery":"broadcast","stream":"audiovideo","source":"p","access":{"read":"ask"}}]}
            """.utf8).write(to: home.appending(path: "cinema.json"))
        let network = "http://127.0.0.1:8740", place = "http://127.0.0.1:8741"
        try run("channel-network", ["-local", "127.0.0.1:8740", "-config", "network.json", "-state", "n"])
        try await Task.sleep(for: .seconds(1))
        try run("channel-service", ["-local", "127.0.0.1:8741", "-config", "cinema.json", "-network", network, "-state", "s"])
        try await Task.sleep(for: .seconds(2))
        func bo(_ arguments: [String]) throws { XCTAssertEqual(try run("channel", ["-home", "bo"] + arguments, wait: true).terminationStatus, 0, "\(arguments)") }
        try bo(["register", "-network", network, "-id", "bo"])
        try bo(["service", "register", place])

        let client = Client(entry: URL(string: network)!)
        let me = try await client.identity(), nothing = try await client.services(matching: "no such thing")
        XCTAssertEqual(me, "ana")
        XCTAssertEqual(nothing, [])
        let found = try await client.services(matching: "films audiovideo")
        XCTAssertEqual(found.map(\.name), ["cinema"])
        let service = try XCTUnwrap(found.first), channel = service.channels[0]
        var before: Standing?
        for _ in 0..<40 where before == nil { // the service takes a moment to see that it is registered
            before = try? await client.standing(service, channel)
            if before == nil { try await Task.sleep(for: .milliseconds(250)) }
        }
        XCTAssertEqual(before, Standing.none)

        let watcher = Watcher(client, service, channel)
        watcher.screen.muted = true
        watcher.start()
        defer { watcher.stop() }
        try await until("the refusal") { watcher.standing == Standing.none }
        XCTAssertFalse(watcher.asked)
        watcher.ask()
        try await until("the request") { watcher.asked }
        try bo(["call", "cinema", "play", "video=a.mp4"])
        try bo(["access", "grant", "cinema/film", "read", "ana"])
        try await until("the picture, without asking again") { watcher.state == .live && watcher.time != nil }
        try await until("what a viewer may use") { watcher.controls == ["list_videos", "player_status"] }
        try bo(["access", "withdraw", "cinema/film", "read", "ana"])
        try await until("the end of access") { watcher.standing == .withdrawn }
        if case .refused(let f) = watcher.state { XCTAssertEqual(f.code, "access_denied") } else { XCTFail("\(watcher.state)") }
    }
}
