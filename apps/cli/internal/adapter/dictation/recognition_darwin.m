//go:build darwin && cgo

#import <AVFoundation/AVFoundation.h>
#import <Speech/Speech.h>

// A standalone executable has no app bundle to carry the TCC usage strings.
__attribute__((used, section("__TEXT,__info_plist")))
static const char infoPlist[] =
    "<?xml version=\"1.0\" encoding=\"UTF-8\"?>"
    "<plist version=\"1.0\"><dict>"
    "<key>CFBundleIdentifier</key><string>io.github.tangerg.flame.cli</string>"
    "<key>CFBundleName</key><string>Flame CLI</string>"
    "<key>NSMicrophoneUsageDescription</key><string>Dictate text into the Flame prompt.</string>"
    "<key>NSSpeechRecognitionUsageDescription</key><string>Transcribe the prompt on this Mac.</string>"
    "</dict></plist>";

static void fail(const char *reason) {
    printf("!%s\n", reason);
    fflush(stdout);
    _Exit(1);
}

@interface FlameSpeechInput : NSObject <AVCaptureAudioDataOutputSampleBufferDelegate>
@property(nonatomic, strong) SFSpeechAudioBufferRecognitionRequest *request;
@end

@implementation FlameSpeechInput
- (void)captureOutput:(AVCaptureOutput *)output didOutputSampleBuffer:(CMSampleBufferRef)sample fromConnection:(AVCaptureConnection *)connection {
    [self.request appendAudioSampleBuffer:sample];
}
@end

static void captureSpeech(SFSpeechRecognizer *recognizer) {
    AVCaptureDevice *mic = [AVCaptureDevice defaultDeviceWithMediaType:AVMediaTypeAudio];
    if (!mic) {
        fail("no microphone available");
    }
    AVCaptureDeviceInput *input = [AVCaptureDeviceInput deviceInputWithDevice:mic error:NULL];
    AVCaptureSession *session = [AVCaptureSession new];
    if (!input || ![session canAddInput:input]) {
        fail("could not attach to the microphone");
    }
    [session addInput:input];

    FlameSpeechInput *speech = [FlameSpeechInput new];
    speech.request = [SFSpeechAudioBufferRecognitionRequest new];
    speech.request.requiresOnDeviceRecognition = YES;
    speech.request.shouldReportPartialResults = YES;
    speech.request.taskHint = SFSpeechRecognitionTaskHintDictation;
    AVCaptureAudioDataOutput *output = [AVCaptureAudioDataOutput new];
    dispatch_queue_t samples = dispatch_queue_create("flame.dictation.samples", DISPATCH_QUEUE_SERIAL);
    [output setSampleBufferDelegate:speech queue:samples];
    if (![session canAddOutput:output]) {
        fail("could not capture audio");
    }
    [session addOutput:output];
    [recognizer recognitionTaskWithRequest:speech.request resultHandler:^(SFSpeechRecognitionResult *result, NSError *error) {
        if (error) {
            fail("speech recognition failed, check microphone and dictation language");
        }
        if (!result) {
            return;
        }
        NSString *line = [result.bestTranscription.formattedString
            stringByReplacingOccurrencesOfString:@"\n" withString:@" "];
        printf("%c%s\n", result.isFinal ? '=' : '+', line.UTF8String);
        fflush(stdout);
        if (result.isFinal) {
            _Exit(0);
        }
    }];
    [session startRunning];
    if (!session.running) {
        fail("could not start the microphone");
    }
    puts("+");
    fflush(stdout);
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
        // The parent closes stdin to finish. Losing the parent must stop capture too.
        while (getchar() != EOF) {}
        [session stopRunning];
        dispatch_async(samples, ^{ [speech.request endAudio]; });
    });
}

int flameDictate(void) {
    @autoreleasepool {
        NSString *language = NSProcessInfo.processInfo.environment[@"FLAME_VOICE_LOCALE"];
        SFSpeechRecognizer *recognizer = language.length
            ? [[SFSpeechRecognizer alloc] initWithLocale:[NSLocale localeWithLocaleIdentifier:language]]
            : [SFSpeechRecognizer new];
        if (!recognizer || !recognizer.supportsOnDeviceRecognition) {
            fail("on-device recognition unavailable for this language, check FLAME_VOICE_LOCALE");
        }
        [SFSpeechRecognizer requestAuthorization:^(SFSpeechRecognizerAuthorizationStatus status) {
            if (status != SFSpeechRecognizerAuthorizationStatusAuthorized) {
                fail("allow Speech Recognition in System Settings");
            }
            [AVCaptureDevice requestAccessForMediaType:AVMediaTypeAudio completionHandler:^(BOOL granted) {
                if (!granted) {
                    fail("allow Microphone access in System Settings");
                }
                dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
                    captureSpeech(recognizer);
                });
            }];
        }];
    }
    dispatch_main();
}
