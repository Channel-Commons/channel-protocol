import AVFoundation
import VideoToolbox
import XCTest

@testable import ChannelKit

/// Fixtures/clip.mp4 is three seconds of the player's own output.
final class FragmentTests: XCTestCase {
    private func clip() throws -> Data {
        try Data(contentsOf: Bundle.module.url(forResource: "Fixtures/clip", withExtension: "mp4")!)
    }

    func testReadsAStreamInSmallPieces() throws {
        let data = try clip()
        for step in [data.count, 1000, 7] {
            var reader = FragmentReader(), found: [FragmentReader.Fragment] = []
            for at in stride(from: 0, to: data.count, by: step) {
                found += try reader.add(data.subdata(in: at..<min(at + step, data.count)))
            }
            XCTAssertGreaterThanOrEqual(found.count, 3)
            let times = found.flatMap { $0.video.map { $0.presentationTimeStamp.seconds } }
            for (a, b) in zip(times, times.dropFirst()) { XCTAssertEqual(b - a, 1 / 30, accuracy: 0.025) }
            for (a, b) in zip(found, found.dropFirst()) { XCTAssertEqual(a.end.seconds, b.start.seconds, accuracy: 0.05) }
            XCTAssertEqual(found[0].audio[0].presentationTimeStamp.seconds, found[0].video[0].presentationTimeStamp.seconds, accuracy: 0.05)
        }
    }

    func testAppleDecodesThePicture() throws {
        var reader = FragmentReader()
        let frames = try reader.add(try clip()).flatMap(\.video)
        var session: VTDecompressionSession?
        XCTAssertEqual(VTDecompressionSessionCreate(allocator: nil, formatDescription: frames[0].formatDescription!, decoderSpecification: nil,
            imageBufferAttributes: nil, outputCallback: nil, decompressionSessionOut: &session), noErr)
        let sizes = Sizes()
        for frame in frames {
            XCTAssertEqual(VTDecompressionSessionDecodeFrame(session!, sampleBuffer: frame, flags: [], infoFlagsOut: nil) { status, _, image, _, _ in
                if status == noErr, let image { sizes.add(CVPixelBufferGetWidth(image)) }
            }, noErr)
        }
        VTDecompressionSessionWaitForAsynchronousFrames(session!)
        XCTAssertEqual(sizes.all, Array(repeating: 1280, count: frames.count))
    }

    func testAppleDecodesTheSound() throws {
        var reader = FragmentReader()
        let sound = try reader.add(try clip()).flatMap(\.audio)
        let from = AVAudioFormat(cmAudioFormatDescription: sound[0].formatDescription!)
        let to = AVAudioFormat(standardFormatWithSampleRate: 48000, channels: 2)!
        let converter = try XCTUnwrap(AVAudioConverter(from: from, to: to))
        var loudest: Float = 0
        for buffer in sound {
            let packets = AVAudioCompressedBuffer(format: from, packetCapacity: AVAudioPacketCount(buffer.numSamples), maximumPacketSize: 8192)
            let raw = try buffer.dataBuffer!.dataBytes()
            raw.withUnsafeBytes { packets.data.copyMemory(from: $0.baseAddress!, byteCount: raw.count) }
            packets.byteLength = UInt32(raw.count)
            packets.packetCount = AVAudioPacketCount(buffer.numSamples)
            var at = 0
            for i in 0..<buffer.numSamples {
                let size = CMSampleBufferGetSampleSize(buffer, at: i)
                packets.packetDescriptions![i] = AudioStreamPacketDescription(mStartOffset: Int64(at), mVariableFramesInPacket: 0, mDataByteSize: UInt32(size))
                at += size
            }
            let pcm = AVAudioPCMBuffer(pcmFormat: to, frameCapacity: AVAudioFrameCount(buffer.numSamples * 1024))!
            let given = Flag()
            var problem: NSError?
            converter.convert(to: pcm, error: &problem) { _, status in
                status.pointee = given.once() ? .haveData : .noDataNow
                return packets
            }
            XCTAssertNil(problem)
            for i in 0..<Int(pcm.frameLength) { loudest = max(loudest, abs(pcm.floatChannelData![0][i])) }
        }
        XCTAssertGreaterThan(loudest, 0.05)
    }

    func testRefusesDamage() throws {
        let good = try clip()
        var reader = FragmentReader()
        XCTAssertThrowsError(try reader.add(Data([0, 0, 0, 2]) + Data("moov".utf8)))
        for seed in 0..<300 { // must throw or carry on, never crash
            var random = SystemRandomNumberGenerator(), bad = good.prefix(20_000)
            _ = seed
            for _ in 0..<8 { bad[Int.random(in: 0..<3000, using: &random)] = UInt8.random(in: 0...255, using: &random) }
            var reader = FragmentReader()
            _ = try? reader.add(Data(bad))
        }
    }
}

private final class Sizes: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [Int] = []
    func add(_ n: Int) { lock.withLock { found.append(n) } }
    var all: [Int] { lock.withLock { found } }
}

private final class Flag: @unchecked Sendable {
    private var used = false
    func once() -> Bool { defer { used = true }; return !used }
}
