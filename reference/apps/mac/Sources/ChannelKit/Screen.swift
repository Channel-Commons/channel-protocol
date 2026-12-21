import AVFoundation
import Foundation

/// Shows the fragments of a live stream with Apple's decoders, and keeps
/// close to the live edge.
@MainActor
public final class Screen {
    public let layer = AVSampleBufferDisplayLayer()
    private var sound = AVSampleBufferAudioRenderer()
    private var clock = AVSampleBufferRenderSynchronizer()
    private var waitingVideo: [CMSampleBuffer] = [], waitingAudio: [CMSampleBuffer] = []
    private var end = CMTime.invalid // of what has arrived
    private var started = false

    /// How much to hold before showing, so that late fragments go unnoticed.
    static let hold = 1.3
    static let most = 2.6

    public private(set) var stalls = 0

    public init() {
        layer.videoGravity = .resizeAspect
        build()
    }

    public var volume: Float = 1 { didSet { sound.volume = volume } }
    public var muted = false { didSet { sound.isMuted = muted } }

    /// The time in the stream of the picture on screen.
    public var time: Double? { started ? clock.currentTime().seconds : nil }
    /// Seconds that have arrived and are not shown yet.
    public var ahead: Double { started && end.isValid ? (end - clock.currentTime()).seconds : 0 }
    public var broken: Bool { layer.sampleBufferRenderer.status == .failed || sound.status == .failed }

    /// Forgets the stream. The last picture stays unless it is cleared.
    public func reset(clear: Bool) {
        clock.setRate(0, time: .zero)
        layer.sampleBufferRenderer.stopRequestingMediaData()
        sound.stopRequestingMediaData()
        layer.sampleBufferRenderer.flush(removingDisplayedImage: clear, completionHandler: nil)
        sound.flush()
        waitingVideo = []
        waitingAudio = []
        end = .invalid
        started = false
        if broken || clear { build() }
    }

    private func build() {
        clock.setRate(0, time: .zero)
        clock.removeRenderer(sound, at: .invalid)
        clock.removeRenderer(layer.sampleBufferRenderer, at: .invalid)
        clock = AVSampleBufferRenderSynchronizer()
        clock.delaysRateChangeUntilHasSufficientMediaData = false
        sound = AVSampleBufferAudioRenderer()
        sound.volume = volume
        sound.isMuted = muted
        clock.addRenderer(layer.sampleBufferRenderer)
        clock.addRenderer(sound)
    }

    public func add(_ fragment: FragmentReader.Fragment) {
        if end.isValid, abs((fragment.start - end).seconds) > 1 { reset(clear: false) } // another timeline
        waitingVideo += fragment.video
        waitingAudio += fragment.audio
        end = end.isValid ? max(end, fragment.end) : fragment.end
        feed()
        if !started {
            let first = [waitingVideo.first, waitingAudio.first].compactMap { $0?.presentationTimeStamp }.min() ?? fragment.start
            if firstTime == nil { firstTime = first }
            guard (end - firstTime!).seconds >= Self.hold else { return }
            started = true
            clock.setRate(1, time: max(firstTime!, end - CMTime(seconds: Self.hold, preferredTimescale: 90_000)))
            firstTime = nil
        }
        keepUp()
    }

    private var firstTime: CMTime?

    private func keepUp() {
        // Measured just after a fragment arrives, when the most is ahead.
        let rate = clock.rate
        if rate == 0 {
            if ahead >= Self.hold { clock.setRate(1, time: clock.currentTime()) }
        } else if ahead > 8 { // asleep, or far behind
            clock.setRate(1, time: end - CMTime(seconds: Self.hold, preferredTimescale: 90_000))
        } else if ahead > Self.most, rate == 1 {
            clock.setRate(1.05, time: clock.currentTime())
        } else if ahead < Self.hold + 0.3, rate > 1 {
            clock.setRate(1, time: clock.currentTime())
        }
    }

    /// Call often. It holds the picture when nothing is left to show.
    public func check() {
        if started, clock.rate > 0, ahead < 0.05 {
            clock.setRate(0, time: clock.currentTime())
            stalls += 1
        }
        feed()
    }

    private func feed() {
        let pictures = layer.sampleBufferRenderer
        while let next = waitingVideo.first, pictures.isReadyForMoreMediaData {
            pictures.enqueue(next)
            waitingVideo.removeFirst()
        }
        while let next = waitingAudio.first, sound.isReadyForMoreMediaData {
            sound.enqueue(next)
            waitingAudio.removeFirst()
        }
    }
}
