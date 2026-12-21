import AVFoundation
import ChannelKit
import SwiftUI

struct WatchView: View {
    let watcher: Watcher
    @AppStorage("volume") private var volume = 1.0
    @AppStorage("muted") private var muted = false
    @AppStorage("queue") private var showsQueue = true
    @State private var awake: NSObjectProtocol?

    var body: some View {
        HStack(spacing: 0) {
            player
            if watcher.controls.contains("show_queue"), showsQueue {
                Divider()
                QueueList(watcher: watcher).frame(width: 260)
            }
        }
    }

    private var player: some View {
        VStack(spacing: 0) {
            ZStack {
                Color.black
                if watcher.channel.stream == "audio" { Image(systemName: "waveform").font(.system(size: 64)).foregroundStyle(.secondary) }
                Picture(layer: watcher.screen.layer).accessibilityLabel(watcher.status?.video?.title ?? watcher.channel.name)
                notice
            }
            controls
        }
        .onAppear(perform: sound)
        .onChange(of: volume, sound)
        .onChange(of: muted, sound)
        .onChange(of: watcher.state == .live, initial: true) { _, live in keepAwake(live) }
        .onDisappear { keepAwake(false) }
    }

    private func sound() {
        watcher.screen.volume = Float(volume)
        watcher.screen.muted = muted
    }

    private func keepAwake(_ on: Bool) {
        if on, awake == nil {
            awake = ProcessInfo.processInfo.beginActivity(options: [.idleDisplaySleepDisabled, .userInitiated], reason: "Watching a channel")
        } else if !on, let token = awake {
            ProcessInfo.processInfo.endActivity(token)
            awake = nil
        }
    }

    @ViewBuilder private var notice: some View {
        switch watcher.state {
        case .live: EmptyView()
        case .connecting: Notice(title: "Connecting") { ProgressView().controlSize(.small) }
        case .interrupted(let why): Notice(title: "Connection lost. Trying again", detail: why) { ProgressView().controlSize(.small) }
        case .offline:
            Notice(title: "Offline", detail: watcher.controls.contains("play") ? "Choose a video to start." : "It starts by itself when something is on.") {
                if watcher.controls.contains("play"), let video = watcher.status?.video { Button("Continue \(video.title)") { watcher.play() } }
            }
        case .refused(let f) where f.code == "access_denied":
            switch watcher.standing {
            case .pending: Notice(title: "The owner has been asked", detail: "This starts by itself when they agree.") { ProgressView().controlSize(.small) }
            case .refused, .withdrawn: Notice(title: "The owner does not let you watch this") { EmptyView() }
            default: Notice(title: "You need access to watch this", detail: watcher.problem) { Button("Ask for Access") { watcher.ask() } }
            }
        case .refused(let f): Notice(title: "This channel cannot be played", detail: f.message) { Button("Try Again") { watcher.retry() } }
        }
    }

    private var controls: some View {
        VStack(spacing: 6) {
            if watcher.controls.contains("seek"), let status = watcher.status, let video = status.video {
                SeekBar(position: watcher.position, length: video.seconds) { watcher.seek($0) }
            }
            HStack(spacing: 14) {
                if watcher.controls.contains("play"), let status = watcher.status {
                    Button { watcher.toggle() } label: {
                        Image(systemName: status.playing ? "pause.fill" : "play.fill").font(.title2).frame(width: 24)
                    }
                    .buttonStyle(.borderless)
                    .disabled(status.video == nil)
                    .help(status.playing ? "Pause for everyone" : "Play for everyone")
                    .accessibilityLabel(status.playing ? "Pause" : "Play")
                    Menu(status.video?.title ?? "Choose a Video") {
                        ForEach(watcher.videos) { video in
                            Button(video.title) { watcher.play(video) }
                        }
                        Divider()
                        Button("Reload List") { Task { await watcher.list() } }
                        if watcher.controls.contains("stop") {
                            Button("Take Offline") { watcher.end() }.disabled(status.mode == "stopped")
                        }
                    }
                    .fixedSize()
                    if watcher.state == .live, !status.reached(at: watcher.time) {
                        ProgressView().controlSize(.small).help("The picture follows in a moment")
                    }
                } else if let video = watcher.status?.video {
                    Text(video.title).lineLimit(1)
                }
                if let next = watcher.status?.next {
                    Text("Next: \(next.title)").font(.callout).foregroundStyle(.secondary).lineLimit(1)
                    if watcher.controls.contains("skip") {
                        Button { watcher.skip() } label: { Image(systemName: "forward.end.fill") }
                            .buttonStyle(.borderless).disabled(watcher.state != .live)
                            .help("Next for everyone").accessibilityLabel("Next")
                    }
                }
                if watcher.status?.starting == true {
                    ProgressView().controlSize(.small).help("Fetching it")
                }
                if let problem = watcher.problem { Text(problem).font(.callout).foregroundStyle(.secondary).lineLimit(1).help(problem) }
                Spacer()
                if watcher.controls.contains("show_queue") {
                    Button { showsQueue.toggle() } label: { Image(systemName: "list.bullet") }
                        .buttonStyle(.borderless).help(showsQueue ? "Hide the queue" : "Show the queue")
                        .accessibilityLabel(showsQueue ? "Hide Queue" : "Show Queue")
                }
                Button { muted.toggle() } label: { Image(systemName: muted || volume == 0 ? "speaker.slash.fill" : "speaker.wave.2.fill").frame(width: 22) }
                    .buttonStyle(.borderless).help("Only on this Mac").accessibilityLabel(muted ? "Unmute" : "Mute")
                Slider(value: $volume, in: 0...1).frame(width: 90).controlSize(.small).accessibilityLabel("Volume")
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
        .background(.bar)
    }
}

/// The queue of a service that keeps one. People with the right to control the
/// channel can choose and remove, for everyone.
struct QueueList: View {
    let watcher: Watcher

    var body: some View {
        List(watcher.queue) { entry in
            let current = watcher.status?.video?.id == entry.id
            HStack(spacing: 8) {
                Image(systemName: current ? "play.fill" : "circle.fill").font(.caption2).opacity(current ? 1 : 0).accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    Text(entry.title).lineLimit(2).fontWeight(current ? .semibold : .regular)
                    Text(entry.note).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                }
            }
            .opacity(entry.ready ? 1 : 0.6)
            .help(entry.problem ?? entry.title)
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(current ? .isSelected : [])
            .contextMenu {
                if watcher.controls.contains("play_entry") { Button("Play Now for Everyone") { watcher.play(entry) }.disabled(!entry.ready || current) }
                if watcher.controls.contains("remove_from_queue") { Button("Remove from Queue", role: .destructive) { watcher.remove(entry) } }
            }
        }
        .overlay { if watcher.queue.isEmpty { Text("The queue is empty").foregroundStyle(.secondary) } }
    }
}

struct Notice<Extra: View>: View {
    let title: String
    var detail: String?
    @ViewBuilder let extra: Extra

    var body: some View {
        VStack(spacing: 8) {
            Text(title).font(.headline)
            if let detail { Text(detail).font(.callout).foregroundStyle(.secondary).multilineTextAlignment(.center) }
            extra
        }
        .padding(20)
        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 12))
        .padding()
    }
}

struct SeekBar: View {
    let position: Double
    let length: Double
    let seek: (Double) -> Void
    @State private var dragged: Double?

    var body: some View {
        HStack(spacing: 10) {
            Text(clock(dragged ?? position))
            Slider(value: Binding(get: { min(dragged ?? position, length) }, set: { dragged = $0 }), in: 0...max(length, 1)) { editing in
                if !editing, let to = dragged {
                    seek(to)
                    dragged = nil
                }
            }
            .controlSize(.small)
            .accessibilityLabel("Position")
            .accessibilityValue(clock(position))
            Text(clock(length)).foregroundStyle(.secondary)
        }
        .font(.callout.monospacedDigit())
    }

}

/// Hosts the layer that shows the stream.
struct Picture: NSViewRepresentable {
    let layer: AVSampleBufferDisplayLayer

    func makeNSView(context: Context) -> NSView {
        let view = NSView()
        view.layer = CALayer()
        view.wantsLayer = true
        layer.frame = view.bounds
        layer.autoresizingMask = [.layerWidthSizable, .layerHeightSizable]
        view.layer?.addSublayer(layer)
        return view
    }

    func updateNSView(_ view: NSView, context: Context) {}
}
