import ChannelKit
import SwiftUI

@main
struct ChannelPlayerApp: App {
    @State private var model = Model()

    var body: some Scene {
        Window("Channel", id: "main") {
            Group {
                if model.client == nil { ConnectView(model: model) } else { BrowserView(model: model) }
            }
            .frame(minWidth: 640, minHeight: 420)
            .task { await model.resume() }
        }
        .defaultSize(width: 1080, height: 700)
        .commands {
            CommandGroup(replacing: .newItem) {
                Button("Leave Network") { model.leave() }.disabled(model.client == nil)
            }
            CommandMenu("Playback") {
                Button(model.watcher?.status?.playing == true ? "Pause for Everyone" : "Play for Everyone") { model.watcher?.toggle() }
                    .keyboardShortcut(.space, modifiers: [])
                Button("Back 10 Seconds") { model.watcher?.skip(-10) }.keyboardShortcut(.leftArrow, modifiers: .command)
                Button("Forward 10 Seconds") { model.watcher?.skip(10) }.keyboardShortcut(.rightArrow, modifiers: .command)
            }
        }
    }
}

extension Watcher {
    func toggle() {
        guard controls.contains("play") else { return }
        if status?.playing == true { pause() } else { play() }
    }
    func skip(_ seconds: Double) {
        guard controls.contains("seek"), status?.video != nil else { return }
        seek(position + seconds)
    }
}

/// `-network URL` on the command line also sets the network, and `-log YES`
/// prints what the player measures.
@MainActor @Observable
final class Model {
    struct Selection: Hashable { let service: String; let path: String }

    var typed = UserDefaults.standard.string(forKey: "network") ?? ""
    private(set) var client: Client?
    private(set) var name = ""
    private(set) var services: [Service] = []
    private(set) var watcher: Watcher?
    private(set) var problem: String?
    private(set) var busy = false
    var selection: Selection? { didSet { if selection != oldValue { open() } } }

    func resume() async {
        if client == nil, !typed.isEmpty { await join() }
        while !Task.isCancelled {
            try? await Task.sleep(for: .seconds(20))
            await refresh()
        }
    }

    func join() async {
        guard let entry = Client.address(typed) else {
            problem = "Enter an address such as channel.example.ts.net"
            return
        }
        busy = true
        defer { busy = false }
        let new = Client(entry: entry)
        do {
            let d = try await new.describe()
            guard d.network.identification?.contains("connection") == true else {
                problem = "\(d.network.name) needs a key, and this app has none"
                return
            }
            services = try await new.services()
            (client, name, problem) = (new, d.network.name, nil)
            UserDefaults.standard.set(entry.absoluteString, forKey: "network")
            let all = services.flatMap { s in s.channels.filter(\.plays).map { Selection(service: s.address, path: $0.path) } }
            let last = UserDefaults.standard.stringArray(forKey: "last") ?? []
            selection = all.first { [$0.service, $0.path] == last } ?? all.first
        } catch {
            let f = error as? Failure
            problem = f?.code == "unauthenticated" ? "This network does not recognise this Mac. Its owner can add it." : error.localizedDescription
        }
    }

    func refresh() async {
        guard let client, let found = try? await client.services() else { return }
        services = found
    }

    func leave() {
        selection = nil
        client = nil
        services = []
        UserDefaults.standard.removeObject(forKey: "network")
    }

    private func open() {
        watcher?.stop()
        watcher = nil
        guard let client, let selection, let service = services.first(where: { $0.address == selection.service }),
            let channel = service.channels.first(where: { $0.path == selection.path }) else { return }
        UserDefaults.standard.set([selection.service, selection.path], forKey: "last")
        let new = Watcher(client, service, channel)
        if UserDefaults.standard.bool(forKey: "log") {
            new.log = { FileHandle.standardError.write(Data("\(Date.now.formatted(.iso8601.time(includingFractionalSeconds: true))) \($0)\n".utf8)) }
        }
        watcher = new
        new.start()
    }
}

struct ConnectView: View {
    @Bindable var model: Model

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Connect to a network").font(.title2.bold())
            Text("Your network recognises this Mac. There is no password.").foregroundStyle(.secondary)
            HStack {
                TextField("Network address", text: $model.typed, prompt: Text("channel.example.ts.net"))
                    .textFieldStyle(.roundedBorder).labelsHidden().accessibilityLabel("Network address")
                    .onSubmit { Task { await model.join() } }
                Button("Connect") { Task { await model.join() } }.keyboardShortcut(.defaultAction).disabled(model.busy)
            }
            if model.busy { ProgressView().controlSize(.small) }
            if let problem = model.problem, !model.busy { Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(.secondary) }
        }
        .frame(width: 420)
        .padding(40)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

struct BrowserView: View {
    @Bindable var model: Model

    var body: some View {
        NavigationSplitView {
            List(selection: $model.selection) {
                ForEach(model.services) { service in
                    let playable = service.channels.filter(\.plays)
                    if !playable.isEmpty {
                        Section {
                            ForEach(playable, id: \.path) { channel in
                                Label {
                                    VStack(alignment: .leading, spacing: 1) {
                                        Text(channel.name)
                                        if let text = channel.afterABreak { Text(text).font(.caption).foregroundStyle(.secondary).lineLimit(2) }
                                    }
                                } icon: { Image(systemName: channel.stream == "audio" ? "waveform" : "play.rectangle") }
                                    .help(channel.description)
                                    .tag(Model.Selection(service: service.address, path: channel.path))
                            }
                        } header: {
                            HStack(spacing: 6) {
                                Text(service.name)
                                if !service.online { Text("not reachable").foregroundStyle(.tertiary) }
                            }
                            .help(service.description)
                        }
                    }
                }
            }
            .navigationSplitViewColumnWidth(min: 160, ideal: 220)
        } detail: {
            if let watcher = model.watcher {
                WatchView(watcher: watcher).id(ObjectIdentifier(watcher))
            } else {
                ContentUnavailableView("Nothing to watch", systemImage: "play.slash", description: Text("Channels that send video or sound appear here."))
            }
        }
        .navigationTitle(model.watcher?.channel.name ?? "Channel")
        .navigationSubtitle(model.watcher.map { "\($0.service.name) on \(model.name)" } ?? model.name)
    }
}
