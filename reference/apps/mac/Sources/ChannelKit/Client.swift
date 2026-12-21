import Foundation

/// Calls a network and its services over REST. It has no key: the network
/// must recognise this device from its connection.
public actor Client {
    /// The drafts this app works with, newest first.
    static let revisions = ["draft-2026-12-21.3", "draft-2026-12-21.2"]
    public nonisolated let entry: URL
    private let session: URLSession
    private var described: [String: Description] = [:]
    private var recognised: String?
    private var older: [String: String] = [:] // the revision to use with a host that refused the newest
    private var tokens: [String: (value: String, until: Date)] = [:]

    public init(entry: URL) {
        self.entry = entry
        let c = URLSessionConfiguration.ephemeral
        c.timeoutIntervalForRequest = 30
        c.httpShouldSetCookies = false
        session = URLSession(configuration: c, delegate: Direct(), delegateQueue: nil)
    }

    /// Accepts what people type, such as `channel.example.ts.net`.
    public static func address(_ typed: String) -> URL? {
        var text = typed.trimmingCharacters(in: .whitespacesAndNewlines)
        while text.hasSuffix("/") { text.removeLast() }
        if !text.contains("://") { text = "https://" + text }
        guard let url = URL(string: text), let host = url.host(), !host.isEmpty, url.path().isEmpty, url.query() == nil, url.user() == nil
        else { return nil }
        let local = ["localhost", "127.0.0.1"].contains(host)
        return url.scheme == "https" || url.scheme == "http" && local ? url : nil
    }

    public func describe(_ base: String? = nil, again: Bool = false) async throws -> Description {
        let base = base ?? entry.absoluteString
        if !again, let known = described[base] { return known }
        let found: Description = try decode(await send(request(base, "GET", "/.well-known/channel")))
        described[base] = found
        return found
    }

    /// Finds the services this person may see, or those that match some words.
    public func services(matching words: String = "") async throws -> [Service] {
        struct Found: Decodable { let services: [Service] }
        let found: Found = try await call(nil, "search", Empty(), query: words.isEmpty ? [] : [URLQueryItem(name: "q", value: words)])
        return found.services
    }

    /// Who the network says this person is.
    public func identity() async throws -> String {
        if let known = recognised { return known }
        _ = try await token(try await describe().service.address)
        return recognised ?? ""
    }

    /// Whether this person may use a channel. Unlike `connect`, asking this
    /// does not wake an offline channel.
    public func standing(_ service: Service, _ channel: Channel, _ right: String = "read") async throws -> Standing {
        struct Found: Decodable { let grants: [Grant] }
        let me = try await identity()
        if !me.isEmpty, service.owner == me { return .owner }
        let found: Found = try await call(service, "list_access", Empty())
        let grant = found.grants.first { $0.identity == me && $0.channel == channel.path && $0.right == right }
        return grant.flatMap { Standing(rawValue: $0.status) } ?? .none
    }

    /// Asks the owner for a right. Some services answer at once.
    public func ask(_ service: Service, _ channel: Channel, _ right: String = "read") async throws -> Standing {
        struct Ask: Encodable { let channel: String; let right: String }
        struct Answer: Decodable { let grant: Grant }
        let answer: Answer = try await call(service, "request_access", Ask(channel: channel.path, right: right))
        return Standing(rawValue: answer.grant.status) ?? .none
    }

    /// Calls an operation of a service, or of the network if there is none.
    public func call<In: Encodable & Sendable, Out: Decodable & Sendable>(_ service: Service?, _ name: String, _ input: In, query: [URLQueryItem] = []) async throws -> Out {
        let base = service?.url ?? entry.absoluteString
        var known = try await describe(base)
        if !known.operations.contains(where: { $0.name == name }) { known = try await describe(base, again: true) }
        guard let op = known.operations.first(where: { $0.name == name }), op.path.hasPrefix("/"), ["GET", "POST"].contains(op.method)
        else { throw Failure(code: "not_found", message: "The service has no operation \(name)") }
        let address = service?.address ?? known.service.address
        var data = Data()
        for attempt in 0..<2 {
            var r = try request(base, op.method, op.path)
            r.setValue("Bearer " + (try await token(address)), forHTTPHeaderField: "Authorization")
            if !query.isEmpty { r.url?.append(queryItems: query) }
            if op.method == "POST" { r.httpBody = try JSONEncoder().encode(input) }
            do {
                data = try await send(r)
                break
            } catch let f as Failure where f.code == "unauthenticated" && attempt == 0 {
                tokens[address] = nil // the network may have restarted with another key
            }
        }
        return try decode(data)
    }

    /// Opens a stream. The bytes arrive until the task is cancelled.
    public func open(_ service: Service, _ url: String) async throws -> AsyncThrowingStream<Data, Error> {
        guard url.hasPrefix(service.url + "/"), let target = URL(string: url)
        else { throw Failure(code: "invalid_request", message: "The service pointed to another host") }
        var r = headers(URLRequest(url: target))
        r.timeoutInterval = 24 * 3600 // an offline channel sends nothing. The caller watches for silence.
        r.setValue("Bearer " + (try await token(service.address)), forHTTPHeaderField: "Authorization")
        let receiver = Receiver()
        let c = URLSessionConfiguration.ephemeral
        c.timeoutIntervalForResource = 7 * 24 * 3600
        let session = URLSession(configuration: c, delegate: receiver, delegateQueue: nil)
        let bytes = AsyncThrowingStream<Data, Error> { out in
            receiver.out = out
            out.onTermination = { _ in session.invalidateAndCancel() }
        }
        session.dataTask(with: r).resume()
        return bytes
    }

    /// Forgets a token that a service refused.
    public func forget(_ service: Service) { tokens[service.address] = nil }

    private func token(_ address: String) async throws -> String {
        if let known = tokens[address], known.until > .now { return known.value }
        struct Ask: Encodable { let audience: String }
        struct Issued: Decodable { let token: String; let identity: String? }
        var r = try request(entry.absoluteString, "POST", "/v1/tokens")
        r.httpBody = try JSONEncoder().encode(Ask(audience: address))
        let issued: Issued = try decode(await send(r))
        recognised = issued.identity ?? recognised
        tokens[address] = (issued.token, .now + 300) // tokens last 10 minutes at most
        return issued.token
    }

    private func request(_ base: String, _ method: String, _ path: String) throws -> URLRequest {
        guard let url = URL(string: base + path) else { throw Failure(code: "invalid_request", message: "The address cannot be used") }
        var r = headers(URLRequest(url: url))
        r.httpMethod = method
        r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        return r
    }

    private func headers(_ request: URLRequest) -> URLRequest {
        var r = request
        r.cachePolicy = .reloadIgnoringLocalCacheData
        r.setValue(older[Self.origin(r)] ?? Self.revisions[0], forHTTPHeaderField: "Channel-Revision")
        return r
    }

    private static func origin(_ r: URLRequest) -> String { "\(r.url?.host() ?? ""):\(r.url?.port ?? 0)" }

    /// Sends a request, and once more if the service only knows an older draft.
    /// Every service is described first, so later requests already know.
    private func send(_ r: URLRequest) async throws -> Data {
        do { return try await sendOnce(r) } catch let f as Failure where f.code == "unsupported_revision" {
            let known = Self.revisions.first { f.supported?.contains($0) == true }
            guard let known, known != r.value(forHTTPHeaderField: "Channel-Revision") else { throw f }
            older[Self.origin(r)] = known
            return try await sendOnce(headers(r))
        }
    }

    private func sendOnce(_ r: URLRequest) async throws -> Data {
        let (data, response) = try await reach { try await self.session.data(for: r) }
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        guard (200..<300).contains(status) else { throw failure(data, status) }
        return data
    }

    private func reach<T: Sendable>(_ work: () async throws -> T) async throws -> T {
        do { return try await work() } catch let e as URLError where e.code != .cancelled {
            throw Failure(code: "unavailable", message: e.localizedDescription)
        }
    }

    private func failure(_ data: Data, _ status: Int) -> Failure {
        Failure.from(data, status)
    }

    private func decode<T: Decodable>(_ data: Data) throws -> T {
        do { return try JSONDecoder().decode(T.self, from: data) } catch {
            throw Failure(code: "unavailable", message: "The answer could not be read")
        }
    }
}

public struct Empty: Codable, Sendable { public init() {} }

extension Failure {
    static func from(_ data: Data, _ status: Int) -> Failure {
        struct Body: Decodable { let error: Failure }
        return (try? JSONDecoder().decode(Body.self, from: data))?.error ?? Failure(code: "unavailable", message: "The service answered \(status)")
    }
}

/// Passes on the bytes of one response. URLSession calls it on one queue.
private final class Receiver: NSObject, URLSessionDataDelegate, @unchecked Sendable {
    var out: AsyncThrowingStream<Data, Error>.Continuation?
    private var refused: (status: Int, body: Data)?

    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest) async -> URLRequest? { nil }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive response: URLResponse) async -> URLSession.ResponseDisposition {
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        if status != 200 { refused = (status, Data()) }
        return .allow
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
        guard let body = refused?.body else {
            out?.yield(data)
            return
        }
        if body.count < 1 << 16 { refused?.body.append(data) }
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        if let refused { out?.finish(throwing: Failure.from(refused.body, refused.status)) }
        else if let error { out?.finish(throwing: Failure(code: "unavailable", message: error.localizedDescription)) }
        else { out?.finish() }
    }
}

/// A service must answer at its own address, so redirects are not followed.
private final class Direct: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest) async -> URLRequest? { nil }
}
