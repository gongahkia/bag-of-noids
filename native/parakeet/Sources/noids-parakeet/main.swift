// noids-parakeet: on-device transcription with NVIDIA Parakeet TDT 0.6B.
//
//   noids-parakeet status     --model v3|v2 --models DIR   → JSON on stdout
//   noids-parakeet install    --model v3|v2 --models DIR   → JSON on stdout, after a pinned download
//   noids-parakeet transcribe --model v3|v2 --models DIR   < 16 kHz mono WAV → text on stdout
//
// v3 covers 25 European languages; v2 is English only. Recordings never
// leave this Mac. Failures print one short line on stderr and never echo
// audio or text.
import AVFoundation
import FluidAudio
import Foundation

let maxInputBytes = 9 * 1024 * 1024

// Each model is pinned to one Hugging Face commit, so the weights cannot
// change after this release of Noids.
let pinned: [String: (version: AsrModelVersion, repo: String, revision: String)] = [
    "v3": (.v3, "FluidInference/parakeet-tdt-0.6b-v3-coreml", "7dd20fe6b1797d35f5e3307e8b1732d9a178edfe"),
    "v2": (.v2, "FluidInference/parakeet-tdt-0.6b-v2-coreml", "ee09c569f73759e6d44c9bd16766f477b2b36d39"),
]

struct Failure: Error { let code: Int32; let message: String }

struct State: Encodable {
    let available: Bool
    let installed: Bool
}

@main
struct Parakeet {
    static func main() async {
        do {
            let arguments = Array(CommandLine.arguments.dropFirst())
            guard arguments.count == 5, arguments[1] == "--model", arguments[3] == "--models",
                let model = pinned[arguments[2]]
            else { throw Failure(code: 2, message: "usage: noids-parakeet status|install|transcribe --model v3|v2 --models DIR") }
            let root = URL(fileURLWithPath: arguments[4], isDirectory: true)
            guard root.path.hasPrefix("/"), !root.path.contains("/../") else { throw Failure(code: 2, message: "invalid models directory") }
            ModelRegistry.revisionOverrides = Dictionary(uniqueKeysWithValues: pinned.values.map { ($0.repo, $0.revision) })
            let directory = root.appendingPathComponent(arguments[2], isDirectory: true).appendingPathComponent("models", isDirectory: true)
            switch arguments[0] {
            case "status": try emit(state(model.version, directory))
            case "install": try emit(await install(model.version, directory))
            case "transcribe": print(try await transcribe(model.version, directory))
            default: throw Failure(code: 2, message: "unknown action")
            }
        } catch let failure as Failure {
            FileHandle.standardError.write(Data((failure.message + "\n").utf8))
            exit(failure.code)
        } catch {
            FileHandle.standardError.write(Data("speech recognition failed\n".utf8))
            exit(1)
        }
    }

    static var appleSilicon: Bool {
        var value: Int32 = 0
        var size = MemoryLayout<Int32>.size
        return sysctlbyname("hw.optional.arm64", &value, &size, nil, 0) == 0 && value == 1
    }

    static func emit(_ value: State) throws {
        FileHandle.standardOutput.write(try JSONEncoder().encode(value))
        FileHandle.standardOutput.write(Data("\n".utf8))
    }

    static func state(_ version: AsrModelVersion, _ directory: URL) -> State {
        State(available: appleSilicon, installed: appleSilicon && AsrModels.modelsExist(at: directory, version: version))
    }

    static func install(_ version: AsrModelVersion, _ directory: URL) async throws -> State {
        guard appleSilicon else { throw Failure(code: 3, message: "Parakeet needs Apple silicon") }
        try FileManager.default.createDirectory(at: directory.deletingLastPathComponent(), withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        do { _ = try await AsrModels.download(to: directory, version: version) } catch { throw Failure(code: 7, message: "the model download did not finish; try again") }
        return state(version, directory)
    }

    static func transcribe(_ version: AsrModelVersion, _ directory: URL) async throws -> String {
        guard state(version, directory).installed else { throw Failure(code: 5, message: "download this model first") }
        var input = Data()
        while let chunk = try FileHandle.standardInput.read(upToCount: 64 * 1024), !chunk.isEmpty {
            input.append(chunk)
            if input.count > maxInputBytes { throw Failure(code: 6, message: "recording is too large") }
        }
        let samples = try pcm(input)
        let models = try await AsrModels.load(from: directory, version: version)
        let manager = AsrManager(config: .default)
        try await manager.loadModels(models)
        var decoder = TdtDecoderState.make(decoderLayers: await manager.decoderLayerCount)
        let result = try await manager.transcribe(samples, decoderState: &decoder)
        return result.text.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// Reads Noids' own recordings: a 44-byte header, then mono 16 kHz signed
    /// 16-bit PCM. Noids checks the format before calling.
    static func pcm(_ data: Data) throws -> [Float] {
        guard data.count > 44, data.prefix(4) == Data("RIFF".utf8), data[8..<12] == Data("WAVE".utf8) else {
            throw Failure(code: 6, message: "the recording is not readable audio")
        }
        let body = data.dropFirst(44)
        var samples = [Float]()
        samples.reserveCapacity(body.count / 2)
        var index = body.startIndex
        while index + 1 < body.endIndex {
            let value = Int16(bitPattern: UInt16(body[index]) | UInt16(body[index + 1]) << 8)
            samples.append(Float(value) / 32768)
            index += 2
        }
        return samples
    }
}
