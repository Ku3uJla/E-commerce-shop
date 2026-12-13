# Circuit Breaker demo (lab 5): order-service -> gRPC -> payment-service.
# Prerequisite: docker compose up --build
#
#   powershell -ExecutionPolicy Bypass -File scripts\cb-demo.ps1
#
# CLOSED -> (series of errors) -> OPEN -> (reset timeout 10 s) -> HALF-OPEN -> (successful call) -> CLOSED

param(
    [string]$BaseUrl = "http://localhost:8080",
    [string]$Token = $env:SHOP_ACCESS_TOKEN
)

if (-not $Token) { throw "Set SHOP_ACCESS_TOKEN to a user or admin JWT before running the circuit breaker demo." }
$headers = @{ Authorization = "Bearer $Token" }

function Check($n, $fail) {
    $url = "$BaseUrl/api/orders/check-payment/order-$n"
    if ($fail) { $url += "?simulateFailure=true" }
    $r = Invoke-RestMethod -Headers $headers $url
    Write-Host ("#{0,2} simulateFailure={1,-5} -> {2,-10} {3}" -f $n, $fail, $r.status, $r.message)
}

Write-Host "== 1. Successful calls (breaker CLOSED)"
1..5 | ForEach-Object { Check $_ $false }

Write-Host "`n== 2. simulate_failure=true: the server answers UNAVAILABLE, the client returns the fallback"
6..13 | ForEach-Object { Check $_ $true }

Write-Host "`n== 3. Breaker OPEN: even normal calls get the fallback at once, the payment service is not called"
14..16 | ForEach-Object { Check $_ $false }

Write-Host "`n== 4. Waiting for the reset timeout (10 s)..."
Start-Sleep -Seconds 11

Write-Host "`n== 5. Trial call in HALF-OPEN: a success closes the breaker"
Check 17 $false
Check 18 $false

Write-Host "`n== Breaker state changes (order-service log):"
docker compose logs --no-log-prefix order-service --since 2m | Select-String "circuit breaker"
