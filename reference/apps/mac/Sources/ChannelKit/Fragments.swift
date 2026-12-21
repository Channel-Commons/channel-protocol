import CoreMedia
import Foundation

/// Reads a fragmented MP4 stream as it arrives and turns each fragment into
/// samples that Apple's decoders take. It handles what this reference sends:
/// H.264 and AAC, with the start of the stream before the first fragment.
public struct FragmentReader {
    public struct Fragment {
        public var video: [CMSampleBuffer] = []
        public var audio: [CMSampleBuffer] = []
        public var start = CMTime.positiveInfinity
        public var end = CMTime.negativeInfinity
    }

    public struct Damaged: Error {
        public let what: String
    }

    private struct Track {
        var id: UInt32 = 0
        var timescale: Int32 = 1
        var shift: Int64 = 0 // where the stream's zero is on this track
        var video = false
        var format: CMFormatDescription?
        var duration: UInt32 = 0, size: UInt32 = 0, flags: UInt32 = 0 // defaults
    }

    private static let largest = 64 << 20
    private var waiting = Data()
    private var tracks: [UInt32: Track] = [:]
    private var moof: Data?

    public init() {}

    public var hasVideo: Bool { tracks.values.contains { $0.video } }

    /// Adds bytes and returns the fragments they complete.
    public mutating func add(_ bytes: Data) throws -> [Fragment] {
        waiting.append(bytes)
        var out: [Fragment] = []
        while waiting.count >= 8 {
            var header = Bytes(waiting)
            var size = Int(try header.u32())
            let type = try header.name()
            if size == 1 { size = Int(clamping: try header.u64()) }
            guard size >= 8, size <= Self.largest else { throw Damaged(what: "a box of \(size) bytes") }
            guard waiting.count >= size else { break }
            let box = waiting.prefix(size)
            waiting = Data(waiting.dropFirst(size))
            switch type {
            case "moov": try begin(box)
            case "moof": moof = Data(box)
            case "mdat":
                guard let moof else { throw Damaged(what: "data without a fragment") }
                out.append(try fragment(moof, Data(box)))
                self.moof = nil
            default: break
            }
        }
        return out
    }

    // MARK: The start of the stream

    private mutating func begin(_ moov: Data) throws {
        tracks = [:]
        var movieScale: UInt32 = 1
        for (type, body) in try Bytes(moov).children() {
            if type == "mvhd" {
                var b = body
                let long = try b.u32() >> 24 == 1
                try b.skip(long ? 16 : 8)
                movieScale = max(1, try b.u32())
            }
            if type == "trak" {
                let track = try self.track(body, movieScale)
                if track.format != nil { tracks[track.id] = track }
            }
        }
        for (type, body) in try Bytes(moov).children() where type == "mvex" {
            for (type, body) in try body.all() where type == "trex" {
                var b = body
                try b.skip(4)
                let id = try b.u32()
                try b.skip(4)
                tracks[id]?.duration = try b.u32()
                tracks[id]?.size = try b.u32()
                tracks[id]?.flags = try b.u32()
            }
        }
        guard !tracks.isEmpty else { throw Damaged(what: "no track that can be played") }
    }

    private func track(_ trak: Bytes, _ movieScale: UInt32) throws -> Track {
        var t = Track()
        var empty: Int64 = 0, mediaTime: Int64 = 0
        for (type, body) in try trak.all() {
            var b = body
            switch type {
            case "tkhd":
                let long = try b.u32() >> 24 == 1
                try b.skip(long ? 16 : 8)
                t.id = try b.u32()
            case "edts":
                for (type, body) in try body.all() where type == "elst" {
                    var b = body
                    let long = try b.u32() >> 24 == 1
                    for _ in 0..<(try b.u32()) {
                        let length = long ? Int64(bitPattern: try b.u64()) : Int64(try b.u32())
                        let at = long ? Int64(bitPattern: try b.u64()) : Int64(Int32(bitPattern: try b.u32()))
                        try b.skip(4)
                        if at < 0 { empty += length } else { mediaTime = at; break }
                    }
                }
            case "mdia":
                for (type, body) in try body.all() {
                    var b = body
                    switch type {
                    case "mdhd":
                        let long = try b.u32() >> 24 == 1
                        try b.skip(long ? 16 : 8)
                        t.timescale = Int32(clamping: max(1, try b.u32()))
                    case "hdlr":
                        try b.skip(8)
                        t.video = try b.name() == "vide"
                    case "minf":
                        for (type, body) in try body.all() where type == "stbl" {
                            for (type, body) in try body.all() where type == "stsd" {
                                var b = body
                                try b.skip(8)
                                t.format = try Self.format(b)
                            }
                        }
                    default: break
                    }
                }
            default: break
            }
        }
        t.shift = mediaTime - empty * Int64(t.timescale) / Int64(movieScale)
        return t
    }

    private static func format(_ entries: Bytes) throws -> CMFormatDescription? {
        guard let (type, body) = try entries.all().first else { return nil }
        var b = body
        switch type {
        case "avc1":
            try b.skip(78)
            for (type, body) in try b.all() where type == "avcC" { return try h264(body) }
        case "mp4a":
            try b.skip(16)
            let channels = try b.u16()
            try b.skip(6)
            let rate = Double(try b.u32() >> 16)
            for (type, body) in try b.all() where type == "esds" {
                var b = body
                try b.skip(4)
                return try aac(cookie: b.rest(), rate: rate, channels: UInt32(channels))
            }
        default: break
        }
        return nil
    }

    private static func h264(_ avcC: Bytes) throws -> CMFormatDescription {
        var b = avcC
        try b.skip(4)
        let length = Int32(try b.u8() & 3) + 1
        var sets: [[UInt8]] = []
        for _ in 0..<(try b.u8() & 31) { sets.append([UInt8](try b.take(Int(try b.u16())))) }
        for _ in 0..<(try b.u8()) { sets.append([UInt8](try b.take(Int(try b.u16())))) }
        guard sets.count >= 2 else { throw Damaged(what: "no picture parameters") }
        // One block holds every set, so the pointers stay valid during the call.
        let joined = sets.flatMap { $0 }
        var made: CMFormatDescription?
        let status = joined.withUnsafeBufferPointer { all in
            var at = 0
            let pointers = sets.map { set in
                defer { at += set.count }
                return all.baseAddress! + at
            }
            return CMVideoFormatDescriptionCreateFromH264ParameterSets(allocator: nil, parameterSetCount: sets.count,
                parameterSetPointers: pointers, parameterSetSizes: sets.map(\.count), nalUnitHeaderLength: length, formatDescriptionOut: &made)
        }
        guard status == noErr, let made else { throw Damaged(what: "picture parameters (\(status))") }
        return made
    }

    private static func aac(cookie: Data, rate: Double, channels: UInt32) throws -> CMFormatDescription {
        var d = AudioStreamBasicDescription(mSampleRate: rate, mFormatID: kAudioFormatMPEG4AAC, mFormatFlags: 0, mBytesPerPacket: 0,
            mFramesPerPacket: 1024, mBytesPerFrame: 0, mChannelsPerFrame: channels, mBitsPerChannel: 0, mReserved: 0)
        var made: CMFormatDescription?
        let status = cookie.withUnsafeBytes {
            CMAudioFormatDescriptionCreate(allocator: nil, asbd: &d, layoutSize: 0, layout: nil, magicCookieSize: $0.count,
                magicCookie: $0.baseAddress, extensions: nil, formatDescriptionOut: &made)
        }
        guard status == noErr, let made else { throw Damaged(what: "sound parameters (\(status))") }
        return made
    }

    // MARK: Fragments

    private struct Sample {
        var duration: UInt32, size: Int, flags: UInt32, offset: Int32
    }

    private func fragment(_ moof: Data, _ mdat: Data) throws -> Fragment {
        var out = Fragment()
        for (type, body) in try Bytes(moof).children() where type == "traf" {
            var track = Track(), decode: Int64 = 0
            for (type, body) in try body.all() {
                var b = body
                switch type {
                case "tfhd":
                    let flags = try b.u32()
                    guard let known = tracks[try b.u32()] else { throw Damaged(what: "an unknown track") }
                    track = known
                    if flags & 0x1 != 0 { throw Damaged(what: "absolute offsets") }
                    if flags & 0x2 != 0 { try b.skip(4) }
                    if flags & 0x8 != 0 { track.duration = try b.u32() }
                    if flags & 0x10 != 0 { track.size = try b.u32() }
                    if flags & 0x20 != 0 { track.flags = try b.u32() }
                case "tfdt":
                    let long = try b.u32() >> 24 == 1
                    decode = long ? Int64(bitPattern: try b.u64()) : Int64(try b.u32())
                case "trun":
                    guard let format = track.format else { throw Damaged(what: "samples before their track") }
                    let flags = try b.u32()
                    let count = try b.u32()
                    guard flags & 0x1 != 0, count > 0, count <= 100_000 else { throw Damaged(what: "a run of \(count) samples") }
                    let from = Int(Int32(bitPattern: try b.u32())) - moof.count
                    let first = flags & 0x4 != 0 ? try b.u32() : nil
                    var samples: [Sample] = []
                    for i in 0..<count {
                        var s = Sample(duration: track.duration, size: Int(track.size), flags: track.flags, offset: 0)
                        if i == 0, let first { s.flags = first }
                        if flags & 0x100 != 0 { s.duration = try b.u32() }
                        if flags & 0x200 != 0 { s.size = Int(try b.u32()) }
                        if flags & 0x400 != 0 { s.flags = try b.u32() }
                        if flags & 0x800 != 0 { s.offset = Int32(bitPattern: try b.u32()) }
                        samples.append(s)
                    }
                    let length = samples.reduce(0) { $0 + $1.size }
                    guard from >= 0, from + length <= mdat.count else { throw Damaged(what: "samples outside the data") }
                    let data = mdat.subdata(in: from..<from + length)
                    let made = try buffers(data, samples, format, track, decode - track.shift)
                    let ticks = samples.reduce(Int64(0)) { $0 + Int64($1.duration) }
                    out.start = min(out.start, CMTime(value: decode - track.shift, timescale: track.timescale))
                    out.end = max(out.end, CMTime(value: decode - track.shift + ticks, timescale: track.timescale))
                    decode += ticks
                    if track.video { out.video += made } else { out.audio += made }
                default: break
                }
            }
        }
        return out
    }

    private func buffers(_ data: Data, _ samples: [Sample], _ format: CMFormatDescription, _ track: Track, _ decode: Int64) throws -> [CMSampleBuffer] {
        // Sound goes in one buffer. Pictures get one each, because each has its own attachments.
        var out: [CMSampleBuffer] = []
        var at = 0, time = decode
        let groups = track.video ? samples.map { [$0] } : [samples]
        for group in groups {
            let length = group.reduce(0) { $0 + $1.size }
            var block: CMBlockBuffer?
            guard CMBlockBufferCreateWithMemoryBlock(allocator: nil, memoryBlock: nil, blockLength: max(length, 1), blockAllocator: nil,
                customBlockSource: nil, offsetToData: 0, dataLength: length, flags: kCMBlockBufferAssureMemoryNowFlag, blockBufferOut: &block) == noErr,
                let block else { throw Damaged(what: "no memory") }
            let copied = data.withUnsafeBytes {
                CMBlockBufferReplaceDataBytes(with: $0.baseAddress! + at, blockBuffer: block, offsetIntoDestination: 0, dataLength: length)
            }
            guard copied == noErr else { throw Damaged(what: "copy (\(copied))") }
            let scale = track.timescale
            var timing = group.map { sample in
                defer { time += Int64(sample.duration) }
                return CMSampleTimingInfo(duration: CMTime(value: Int64(sample.duration), timescale: scale),
                    presentationTimeStamp: CMTime(value: time + Int64(sample.offset), timescale: scale),
                    decodeTimeStamp: track.video ? CMTime(value: time, timescale: scale) : .invalid)
            }
            var sizes = group.map(\.size)
            var buffer: CMSampleBuffer?
            let status = CMSampleBufferCreateReady(allocator: nil, dataBuffer: block, formatDescription: format, sampleCount: group.count,
                sampleTimingEntryCount: timing.count, sampleTimingArray: &timing, sampleSizeEntryCount: sizes.count, sampleSizeArray: &sizes,
                sampleBufferOut: &buffer)
            guard status == noErr, let buffer else { throw Damaged(what: "a sample (\(status))") }
            if track.video, group[0].flags & 0x10000 != 0,
                let all = CMSampleBufferGetSampleAttachmentsArray(buffer, createIfNecessary: true) as? [NSMutableDictionary] {
                all.first?[kCMSampleAttachmentKey_NotSync] = true
            }
            out.append(buffer)
            at += length
        }
        return out
    }
}

/// A cursor over a box that refuses to read past its end.
struct Bytes {
    private var data: Data
    init(_ data: Data) { self.data = data }

    mutating func take(_ n: Int) throws -> Data {
        guard n >= 0, data.count >= n else { throw FragmentReader.Damaged(what: "a box that ends early") }
        defer { data = data.dropFirst(n) }
        return data.prefix(n)
    }
    mutating func skip(_ n: Int) throws { _ = try take(n) }
    mutating func u8() throws -> UInt8 { try take(1).first! }
    mutating func u16() throws -> UInt16 { try take(2).reduce(0) { $0 << 8 | UInt16($1) } }
    mutating func u32() throws -> UInt32 { try take(4).reduce(0) { $0 << 8 | UInt32($1) } }
    mutating func u64() throws -> UInt64 { try take(8).reduce(0) { $0 << 8 | UInt64($1) } }
    mutating func name() throws -> String { String(decoding: try take(4), as: UTF8.self) }
    func rest() -> Data { Data(data) }

    /// The boxes inside a whole box, after its own header.
    func children() throws -> [(String, Bytes)] {
        var b = self
        try b.skip(8)
        return try b.all()
    }

    func all() throws -> [(String, Bytes)] {
        var b = self, out: [(String, Bytes)] = []
        while b.data.count >= 8 {
            let size = Int(try b.u32()), type = try b.name()
            guard size >= 8 else { throw FragmentReader.Damaged(what: "a box of \(size) bytes") }
            out.append((type, Bytes(try b.take(size - 8))))
        }
        return out
    }
}
