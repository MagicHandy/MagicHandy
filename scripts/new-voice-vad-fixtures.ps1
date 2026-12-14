# Generate the two synthetic English voices for compare-voice-vad.py.
# SAPI writes files only. No default audio output or recording device is used.
param(
    [Parameter(Mandatory)][string]$OutputDirectory,
    [int]$Rate = 0
)

$ErrorActionPreference = 'Stop'
if (Test-Path -LiteralPath $OutputDirectory) { throw 'Choose a new directory for the synthetic clips.' }
$destination = New-Item -ItemType Directory -Path $OutputDirectory
$voices = @(
    @{ Name = 'David'; Prefix = ''; Lines = @(
        'Stop.', 'Pause.', 'Keep the same speed.', 'Please slow down a little.',
        'What is playing right now?', 'Tell me how to change the pattern without changing the speed.'
    ) },
    @{ Name = 'Zira'; Prefix = 'z'; Lines = @(
        'Stop.', 'Pause.', 'Please continue.', 'Do not stop yet.',
        'Keep the speed the same.', 'I want to know which pattern is playing.'
    ) }
)
$speaker = New-Object -ComObject SAPI.SpVoice
$speaker.Rate = $Rate
foreach ($voice in $voices) {
    $token = $speaker.GetVoices() | Where-Object { $_.GetDescription().Contains($voice.Name) } | Select-Object -First 1
    if ($null -eq $token) { throw "Install the Windows $($voice.Name) voice to generate this fixture." }
    $speaker.Voice = $token
    for ($i = 0; $i -lt $voice.Lines.Count; $i++) {
        $path = Join-Path $destination.FullName "$($voice.Prefix)$i.wav"
        $stream = New-Object -ComObject SAPI.SpFileStream
        $stream.Format.Type = 18 # SAFT16kHz16BitMono
        $stream.Open($path, 3, $false)
        try {
            $speaker.AudioOutputStream = $stream
            $null = $speaker.Speak($voice.Lines[$i], 0)
        } finally {
            $stream.Close()
        }
    }
}
