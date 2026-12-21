import XCTest

@testable import ChannelKit

final class ClientTests: XCTestCase {
    func testAddresses() {
        for (typed, want) in [("channel.example.ts.net", "https://channel.example.ts.net"), (" https://a.example/ ", "https://a.example"),
            ("http://127.0.0.1:8700", "http://127.0.0.1:8700")] {
            XCTAssertEqual(Client.address(typed)?.absoluteString, want)
        }
        for bad in ["", "http://a.example", "https://a.example/path", "https://u@a.example", "file:///etc", "https://a.example?x=1"] {
            XCTAssertNil(Client.address(bad), bad)
        }
    }

    func testComingBack() throws {
        func channel(_ more: String) throws -> Channel {
            try JSONDecoder().decode(Channel.self, from: Data(#"{"name":"F","description":"F","path":"/f","delivery":"broadcast","stream":"video"\#(more)}"#.utf8))
        }
        XCTAssertEqual(try channel(#","on_wake":"resume""#).afterABreak, "After a break, continues where it stopped")
        XCTAssertEqual(try channel(#","on_wake":"skip_ahead""#).afterABreak, "After a break, skips ahead to where it would be")
        XCTAssertEqual(try channel(#","on_wake":"restart""#).afterABreak, "After a break, starts from the beginning")
        XCTAssertNil(try channel("").afterABreak)
        XCTAssertNil(try channel(#","on_wake":"later""#).afterABreak)
    }

    func testEventsInPieces() {
        let stream = Data(": joined\n\nid: 1\ndata: {\"content\":\"é one\"}\n\n: waiting\n\nid: 2\ndata: {\"content\":\"two\"}\n\n".utf8)
        for step in [1, 5, 1000] {
            var reader = EventReader(), found: [String] = []
            for at in stride(from: 0, to: stream.count, by: step) {
                found += reader.add(stream.subdata(in: at..<min(at + step, stream.count))).compactMap(\.content)
            }
            XCTAssertEqual(found, ["é one", "two"])
        }
    }

    func testPositionFollowsThePicture() throws {
        func status(_ mode: String, at position: Int = 40, _ time: Int = 100) throws -> PlayerStatus {
            try JSONDecoder().decode(PlayerStatus.self, from: Data("""
                {"state":"live","mode":"\(mode)","video":{"video":"a","title":"A","seconds":60},"position":\(position),"media_time":\(time)}
                """.utf8))
        }
        XCTAssertNil(try status("playing").next)
        let playing = try status("playing"), paused = try status("paused")
        XCTAssertFalse(playing.reached(at: 98))
        XCTAssertEqual(playing.position(at: 98), 40)
        XCTAssertEqual(playing.position(at: 105), 45)
        XCTAssertEqual(playing.position(at: 500), 60)
        XCTAssertEqual(paused.position(at: 105), 40)
        XCTAssertTrue(try status("playing", at: 50, 110).continues(playing))
        XCTAssertFalse(try status("playing", at: 20, 110).continues(playing))
        XCTAssertFalse(try status("paused", at: 50, 110).continues(playing))
        XCTAssertTrue(try status("paused", at: 40, 110).continues(paused))
    }

    func testReadsAQueue() throws {
        let raw = #"[{"entry":"e1","title":"Tape","source":"Tapes","seconds":3725.4,"state":"ready","extra":1},{"entry":"e2","title":"New","seconds":0,"state":"checking"},{"entry":"e3","title":"Bad","seconds":0,"state":"failed","problem":"This file cannot be played"},{"entry":"e4","title":"Plain","seconds":61}]"#
        let queue = try JSONDecoder().decode([QueueEntry].self, from: Data(raw.utf8))
        XCTAssertEqual(queue.map(\.note), ["1:02:05 · Tapes", "Checking…", "This file cannot be played", "1:01"])
        XCTAssertEqual(queue.map(\.ready), [true, false, false, true])
    }
}
