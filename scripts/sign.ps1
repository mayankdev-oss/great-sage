# The test key exists only in this build process. Never install it as a trust root.
function New-TestSigner {
    $key = [Security.Cryptography.RSA]::Create(3072)
    $request = [Security.Cryptography.X509Certificates.CertificateRequest]::new('CN=Family Vault Development Test Only', $key, 'SHA256', [Security.Cryptography.RSASignaturePadding]::Pkcs1)
    $usage = [Security.Cryptography.OidCollection]::new()
    [void]$usage.Add([Security.Cryptography.Oid]::new('1.3.6.1.5.5.7.3.3'))
    $request.CertificateExtensions.Add([Security.Cryptography.X509Certificates.X509EnhancedKeyUsageExtension]::new($usage, $true))
    $cert = $request.CreateSelfSigned([DateTimeOffset]::UtcNow.AddMinutes(-5), [DateTimeOffset]::UtcNow.AddDays(30))
    $key.Dispose()
    return $cert
}

function Set-VaultSignature {
    param(
        [Parameter(Mandatory)][string]$Path,
        [Parameter(Mandatory)][Security.Cryptography.X509Certificates.X509Certificate2]$Certificate,
        [switch]$TestSigning,
        [string]$TimestampServer
    )
    $options = @{
        FilePath = $Path
        Certificate = $Certificate
        HashAlgorithm = 'SHA256'
        IncludeChain = 'NotRoot'
    }
    if (!$TestSigning) {
        if (!$TimestampServer) { throw 'Specify the timestamp server for release signing.' }
        $options.TimestampServer = $TimestampServer
    }
    $null = Set-AuthenticodeSignature @options
    $signature = Get-AuthenticodeSignature -LiteralPath $Path
    if ($signature.SignatureType -ne 'Authenticode' -or !$signature.SignerCertificate -or
        $signature.SignerCertificate.Thumbprint -ne $Certificate.Thumbprint) { throw 'Signer mismatch' }
    if ($TestSigning) {
        if ($signature.Status -notin 'UnknownError','NotTrusted') { throw "Unexpected test signature status $($signature.Status)" }
    } elseif ($signature.Status -ne 'Valid' -or !$signature.TimeStamperCertificate) {
        throw 'The release signature requires a trusted publisher and timestamp.'
    }
}
