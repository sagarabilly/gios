# Fetches the optional AI report writer, about 2.5 GB.
#
#   llama.cpp   MIT licence         from the project's own GitHub releases
#   Qwen3-4B    Apache 2.0 licence  from Qwen's own Hugging Face page
#
# Both files must match the checksums below or they are deleted unused.
# Everything stays in the "runtime" folder; delete that folder to go back to
# the rule-based writer. Nothing is installed and nothing needs an account.

$ErrorActionPreference = 'Stop'
$runtime = Join-Path (Split-Path $PSScriptRoot) 'runtime'

$files = @(
    @{
        Name = 'llama.cpp b13700 (Windows, CPU)'
        Url  = 'https://github.com/ggml-org/llama.cpp/releases/download/b13700/llama-b13700-bin-win-cpu-x64.zip'
        Sha  = '45924d0d980aeb9739d983c01d68c2dbffbad322d2f00a3c6aacac7488dfc25c'
        Path = Join-Path $runtime 'llama.zip'
    },
    @{
        Name = 'Qwen3-4B, 4-bit'
        Url  = 'https://huggingface.co/Qwen/Qwen3-4B-GGUF/resolve/bc640142c66e1fdd12af0bd68f40445458f3869b/Qwen3-4B-Q4_K_M.gguf'
        Sha  = '7485fe6f11af29433bc51cab58009521f205840f5b4ae3a32fa7f92e8534fdf5'
        Path = Join-Path $runtime 'model\Qwen3-4B-Q4_K_M.gguf'
    }
)

foreach ($f in $files) {
    New-Item -ItemType Directory -Force (Split-Path $f.Path) | Out-Null
    if ((Test-Path $f.Path) -and (Get-FileHash $f.Path -Algorithm SHA256).Hash -eq $f.Sha) {
        "$($f.Name): already here"
        continue
    }
    "$($f.Name): downloading"
    $part = "$($f.Path).part"
    & curl.exe --location --fail --retry 5 --continue-at - --user-agent 'open-data-client/1.0' --silent --show-error --output $part $f.Url
    if ($LASTEXITCODE -ne 0) { throw "$($f.Name): the download failed. Run this script again to resume it." }
    if ((Get-FileHash $part -Algorithm SHA256).Hash -ne $f.Sha) {
        Remove-Item $part
        throw "$($f.Name): the checksum does not match, so the file was deleted."
    }
    Move-Item -Force $part $f.Path
    "$($f.Name): verified"
}

$llama = Join-Path $runtime 'llama'
if (-not (Test-Path (Join-Path $llama 'llama-server.exe'))) {
    Expand-Archive (Join-Path $runtime 'llama.zip') $llama -Force
}
'Ready. GIOS will use it for the next report.'
