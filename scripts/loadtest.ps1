param(
    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]]$ArgsList
)

$ErrorActionPreference = "Stop"

Push-Location $PSScriptRoot\..
try {
    & go run .\cmd\loadtest @ArgsList
}
finally {
    Pop-Location
}
