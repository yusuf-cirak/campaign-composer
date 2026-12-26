# River, Fiber ve loglama araçlarının doğrulanması

Type: research
Status: resolved

## Question

Kararların dayandığı davranışlar resmi kaynaktan ve gerekirse atılacak küçük bir denemeyle doğrulanır:

- **Gönderim zinciri:** River'ın varsayılan tekilliği `completed` işleri de sayar. `completed` çıkarılınca, biten iş ve sonraki iş aynı transaction'da yazılabiliyor mu? Zamanlanmış iş, çöken iş ve zinciri yeniden başlatan periyodik iş ne yapar?
- **River client'ı:** `api` yalnızca iş ekleyen, worker'sız bir client kullanabilir mi? Worker'ların use case'e, use case'in client'a ihtiyaç duyması elle kurulumda nasıl çözülür?
- **River log ve iz:** `*slog.Logger` zap'e nasıl bağlanır? `otelriver` iz bilgisini işle taşır mı?
- **Fiber v3:** SSE'de kopma, düzgün kapanma, istek bitince geçersiz olan değerler, `context` ve OpenTelemetry eklentisi.
- **zap ve OpenTelemetry:** `otelzap` köprüsü trace ve span kimliğini, scope'u nasıl ekler? Span'in özellikleri loga kendiliğinden geçer mi?
- **sonic:** Go 1.27 desteği, bilinmeyen alanı reddetme, büyük/küçük harf ve tekrar eden alan davranışı.
- **rueidis:** Valkey 9 ile Stream okuma ve yazma, bekleyerek okuma, `rueidisotel`.
- **Süreç yaşam döngüsü:** `errgroup` olmadan, Go'nun kendi araçlarıyla ilk hatada hepsini durdurma ve düzgün kapanma.

## Answer

Ayrıntı, kaynaklar ve deneme kodu: `research/backend-libraries` branch'i (`git show research/backend-libraries:docs/wayfinder/backend/research/kutuphaneler.md`). Aksi yazmıyorsa sonuçlar gerçek Postgres 17.12 ve Valkey 9.2.2 ile ölçüldü.

- **Gönderim zinciri:** `completed` tekillikten çıkarılınca çalışır, ama sıra önce `JobCompleteTx`, sonra `InsertTx` olmalıdır. Ters sırada ekleme hata vermeden atlanır ve zincir kopar. Transaction hatası worker'dan döndürülmezse de zincir kopar.
- **İleri tarihli iş yeni kampanyayı bekletir:** Sonraki tur 15 dakika sonraya kuruluysa "şimdi başla" eklemesi ve 5 saniyelik periyodik iş atlanır. Aynı transaction'da `JobRetryTx` bekleyen işi öne çeker.
- **Çökme:** Öldürülen işin yeniden başlaması 78-79 saniye sürdü. Beklenen aralık 60-95 saniyedir (çıkarım). Gönderim worker'ı kısa bir `NextRetry` vermezse varsayılan bekleme eklenir.
- **River client'ı:** Worker'sız, yalnızca iş ekleyen client çalışır ve elle kurulumdaki döngüyü çözer. `otelriver` iki client'a da takılır.
- **Loglar:** Trace ve span kimliği yalnızca loga `context` verilirse eklenir. Scope, logger'ın `Named` adıdır. Span özellikleri loga geçmez; context'teki tek anahtarı okuyan küçük işleyiciler aynı alanları hem span'e hem loga yazdı.
- **River logları:** `zapslog` 1.0 öncesidir ve context'i atar; küçük bir sarmalayıcı bunu düzeltti. River'ın kendi hata kaydında iz yine yoktur.
- **otelriver:** İşi aynı ize bağlamaz, link verir. Önüne konan küçük bir middleware aynı ize bağlar.
- **Fiber:** SSE isteğinin span'i akış bitince değil, handler dönünce biter. Handler `stream.Context()`'i izlerse açık akışla kapanma 100 ms sürdü. İstemci kopunca normal handler'ın context'i iptal olmaz.
- **sonic:** Sıkı ayarla bilinmeyen ve farklı harfli alanı reddeder, tekrar eden alanı reddedemez. Go 1.27'deki `encoding/json/v2` reddeder.
- **rueidis:** Stream okuma, yazma ve iptal çalışır. Valkey açılışta kapalıysa normal kurulum client vermez.
- **Yaşam döngüsü:** Standart kütüphane yeterlidir; Linux'ta SIGTERM ile denendi.
- **Doğrulanmadı:** Gerçek OTLP collector, ölen liderin yerine geçen worker, okumayan SSE istemcisi, nginx arkası, arm64'te sonic. koanf incelenmedi.
