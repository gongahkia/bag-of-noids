// swift-tools-version: 6.2
// noids-parakeet: on-device transcription with NVIDIA Parakeet through
// FluidAudio's Core ML build. `make` builds it into runtime/.
import PackageDescription

let package = Package(
    name: "noids-parakeet",
    platforms: [.macOS(.v14)],
    dependencies: [
        // Exact release. No traits: speech recognition only, so neither the
        // prebuilt text-normalization binary nor the TTS or diarization code is
        // fetched or linked.
        .package(url: "https://github.com/FluidInference/FluidAudio.git", exact: "0.18.7", traits: []),
    ],
    targets: [
        .executableTarget(
            name: "noids-parakeet",
            dependencies: [.product(name: "FluidAudio", package: "FluidAudio")]
        ),
    ]
)
