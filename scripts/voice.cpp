// A single process owns the model throughout a subtitle export.
#include "c-api.h"
#include <iostream>
#include <string>
#include <unistd.h>

int main(int argc, char **argv) {
    if (argc != 4 || chdir(argv[1]) != 0) return 1;
    SherpaOnnxOfflineTtsConfig cfg{};
    cfg.model.num_threads = 3;
    cfg.model.provider = "cpu";
    cfg.max_num_sentences = 1;
    cfg.silence_scale = 1;
    cfg.rule_fsts = "date-zh.fst,number-zh.fst,phone-zh.fst";
    auto &model = cfg.model.kokoro;
    model.model = "model.int8.onnx";
    model.voices = "voices.bin";
    model.tokens = "tokens.txt";
    model.lexicon = "lexicon-us-en.txt,lexicon-zh.txt";
    model.length_scale = 1;
    const auto *tts = SherpaOnnxCreateOfflineTts(&cfg);
    if (!tts) return 2;
    SherpaOnnxGenerationConfig generation{};
    generation.speed = std::stof(argv[3]);
    generation.silence_scale = 1;
    std::string text;
    while (std::cin >> generation.sid && std::getline(std::cin, text)) {
        const auto *audio = SherpaOnnxOfflineTtsGenerateWithConfig(
            tts, text.c_str(), &generation, nullptr, nullptr);
        bool ok = audio && audio->n > 0 &&
            SherpaOnnxWriteWave(audio->samples, audio->n, audio->sample_rate, argv[2]);
        if (audio) SherpaOnnxDestroyOfflineTtsGeneratedAudio(audio);
        if (!ok) break;
        std::cout << "ok" << std::endl;
    }
    SherpaOnnxDestroyOfflineTts(tts);
    return 0;
}
