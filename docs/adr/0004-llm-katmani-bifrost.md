# LLM çağrıları süreç içindeki Bifrost ile yapılır

Bütün modeller tek formatta çağrılmalı ve retry yalnızca bizim kodumuzda olmalıdır. Bifrost bunu ek servis olmadan sağlar.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D35.

## Elenen seçenekler

- LiteLLM: en yaygın olanıdır (65.747 yıldız) ama ayrı bir Python servisidir. Bifrost denemesi başarısız olursa yedek plandır.
- any-llm-go: çok daha az kullanılır ve altındaki SDK'nın retry'ını kapatan bir ayar bulunamadı.
- Resmi Anthropic SDK: yalnızca Claude'u destekler.

## Kurulum notu

Bifrost v1.21.0 yalnızca kendi `mcp-go` fork'uyla derlenir ve `replace` satırı bağımlı projeye geçmez. Bu yüzden aynı satır bizim `go.mod` dosyamızda da vardır; Bifrost güncellenince birlikte güncellenmelidir.
