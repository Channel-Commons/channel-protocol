import Foundation

/// Takes the items out of an event stream as its bytes arrive.
public struct EventReader {
    public struct Item: Decodable, Sendable {
        public let content: String?
    }
    private var line = Data()
    public init() {}

    public mutating func add(_ bytes: Data) -> [Item] {
        var out: [Item] = []
        for part in bytes.split(separator: 10, omittingEmptySubsequences: false).enumerated() {
            if part.offset > 0 {
                if line.starts(with: Data("data: ".utf8)), let item = try? JSONDecoder().decode(Item.self, from: line.dropFirst(6)) { out.append(item) }
                line = Data()
            }
            if line.count < 1 << 20 { line.append(contentsOf: part.element) }
        }
        return out
    }
}
