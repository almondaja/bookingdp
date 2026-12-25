$auth = Get-Content "C:\Users\HIDDEN\AppData\Roaming\com.vercel.cli\Data\auth.json" | ConvertFrom-Json
$token = $auth.token; if (-not $token) { $token = $auth.data.token }
# Set rootDirectory so git-triggered builds build the backend dir directly
$body = '{"rootDirectory":"bookingdp/backend"}'
$null = & curl.exe -s -X PATCH "https://api.vercel.com/v9/projects/bookingdp-api?teamId=almondajas-projects" -H "Authorization: Bearer $token" -H "Content-Type: application/json" -d $body
Write-Host "rootDirectory PATCH sent"
# Verify
$proj = & curl.exe -s "https://api.vercel.com/v9/projects/bookingdp-api?teamId=almondajas-projects" -H "Authorization: Bearer $token" | ConvertFrom-Json
Write-Host ("rootDirectory now: " + $proj.rootDirectory)
