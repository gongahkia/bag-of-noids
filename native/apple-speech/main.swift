// noids-apple-speech: on-device transcription through macOS 26's SpeechAnalyzer.
//
//   noids-apple-speech status     [--locale en-SG]   → JSON on stdout
//   noids-apple-speech install    [--locale en-SG]   → JSON on stdout, after Apple's model is installed
//   noids-apple-speech transcribe [--locale en-SG]   < 16 kHz mono WAV → text on stdout
//
// Recordings never leave this Mac. The WAV is written to a private temporary
// file only because SpeechAnalyzer reads audio files, and it is removed before
// exit. Failures print one short line on stderr and never echo audio or text.
import AVFoundation
import Foundation
import Speech

let maxInputBytes = 9 * 1024 * 1024

struct Failure: Error { let code: Int32; let message: String }

struct State: Encodable {
  let available: Bool
  let supported: Bool
  let installed: Bool
  let locale: String
}

@main
struct AppleSpeech {
  static func main() async {
    do {
      let arguments = Array(CommandLine.arguments.dropFirst())
      guard let action = arguments.first else { throw Failure(code: 2, message: "usage: noids-apple-speech status|install|transcribe [--locale tag]") }
      var requested = Locale.current
      if arguments.count == 3, arguments[1] == "--locale" {
        let tag = arguments[2]
        guard tag.count <= 35, tag.allSatisfy({ $0.isASCII && ($0.isLetter || $0.isNumber || $0 == "-" || $0 == "_") }) else {
          throw Failure(code: 2, message: "invalid locale")
        }
        requested = Locale(identifier: tag)
      } else if arguments.count != 1 {
        throw Failure(code: 2, message: "unexpected arguments")
      }
      switch action {
      case "status": try emit(await state(for: requested))
      case "install": try emit(await install(requested))
      case "transcribe": print(try await transcribe(requested))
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

  static func emit(_ value: State) throws {
    FileHandle.standardOutput.write(try JSONEncoder().encode(value))
    FileHandle.standardOutput.write(Data("\n".utf8))
  }

  static func state(for requested: Locale) async -> State {
    guard SpeechTranscriber.isAvailable else { return State(available: false, supported: false, installed: false, locale: "") }
    guard let locale = await SpeechTranscriber.supportedLocale(equivalentTo: requested) else {
      return State(available: true, supported: false, installed: false, locale: requested.identifier)
    }
    let installed = await SpeechTranscriber.installedLocales.contains { $0.identifier == locale.identifier }
    return State(available: true, supported: true, installed: installed, locale: locale.identifier)
  }

  static func transcriber(_ requested: Locale) async throws -> (SpeechTranscriber, State) {
    let current = await state(for: requested)
    guard current.available else { throw Failure(code: 3, message: "on-device transcription is unavailable on this Mac") }
    guard current.supported else { throw Failure(code: 4, message: "this language is not supported") }
    return (SpeechTranscriber(locale: Locale(identifier: current.locale), preset: .transcription), current)
  }

  static func install(_ requested: Locale) async throws -> State {
    let (module, _) = try await transcriber(requested)
    if let request = try await AssetInventory.assetInstallationRequest(supporting: [module]) {
      try await request.downloadAndInstall()
    }
    return await state(for: requested)
  }

  static func transcribe(_ requested: Locale) async throws -> String {
    let (module, current) = try await transcriber(requested)
    guard current.installed else { throw Failure(code: 5, message: "install this language first") }
    var input = Data()
    while let chunk = try FileHandle.standardInput.read(upToCount: 64 * 1024), !chunk.isEmpty {
      input.append(chunk)
      if input.count > maxInputBytes { throw Failure(code: 6, message: "recording is too large") }
    }
    let directory = FileManager.default.temporaryDirectory.appendingPathComponent("noids-apple-speech-" + UUID().uuidString, isDirectory: true)
    try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
    defer { try? FileManager.default.removeItem(at: directory) }
    let file = directory.appendingPathComponent("recording.wav")
    guard FileManager.default.createFile(atPath: file.path, contents: input, attributes: [.posixPermissions: 0o600]) else {
      throw Failure(code: 1, message: "could not stage the recording")
    }
    let audio: AVAudioFile
    do { audio = try AVAudioFile(forReading: file) } catch { throw Failure(code: 6, message: "the recording is not readable audio") }
    let analyzer = try await SpeechAnalyzer(inputAudioFile: audio, modules: [module], finishAfterFile: true)
    var text = ""
    for try await result in module.results { text += String(result.text.characters) }
    _ = analyzer
    return text.trimmingCharacters(in: .whitespacesAndNewlines)
  }
}
