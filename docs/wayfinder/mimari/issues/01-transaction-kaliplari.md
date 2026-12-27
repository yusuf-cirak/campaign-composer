# Go'da katmanlı mimaride transaction kalıpları

Type: research
Status: resolved

## Question

Birden çok nesneyi ve bir River işini aynı transaction'da değiştiren bir use case, adım sırasını kendisi yönetirken transaction'ı nasıl kullanır?

- wild-workouts ve ThreeDotsLabs yazıları hangi kalıpları önerir: `updateFn`, transaction'a bağlı repository'ler veren sağlayıcı, `context` içinde transaction, outbox?
- Her kalıpta yazmanın yanlışlıkla transaction dışında kalması nasıl önlenir? ADR 0012 callback ve `context` kalıplarını bu nedenle elemişti.
- Kilit sırası ve toplu SQL her kalıpta nerede durur?

## Answer

Ayrıntı ve kaynaklar: `research/transaction-kaliplari` branch'i, `docs/research/transaction-kaliplari.md` (`git show f48056f:docs/research/transaction-kaliplari.md`).

- **ThreeDotsLabs'in tercihi:** Önce `updateFn`. Transaction'a bağlı nesne veren sağlayıcıyı yalnızca kenar durumlar için önerir ve `FOR UPDATE` ile riskli bulur. `context` içinde transaction'a karşıdır.
- **Saf karar fonksiyonu bize tek başına yetmez:** Sıradaki iş, batch'in tümünün başarısız olması, bekleme süresi ve hedef sayıları ancak önceki yazmalardan sonra bilinir.
- **ADR 0012'nin itirazı sağlayıcı için kısmen geçerlidir:** Yazma metotları yalnızca transaction'a bağlı interface'te durursa dışarıya yazan kod derlenmez. Dışarıdan okuma yine derlenir.
- **Kilit sırası:** `updateFn`'de store'da kalır. Sağlayıcıda tablolar arası sıra use case'e geçer; en riskli akış webhook'tur, çünkü kampanya başına döngü sırayı bozar.
- **River:** `InsertTx` ve `JobCompleteTx`, `pgx.Tx` ister; River adımları her seçenekte adaptörün arkasında kalır.
- **Karara kalan üç seçenek:** bugünkü düzen, işleri de içeren daha büyük bir karar değeri, iri adımlar sunan sağlayıcı. Akışlara göre karışık kullanılabilir.
- **Denenmeyen:** Sağlayıcı bu repoda yazılmadı, hızı ölçülmedi.
- **Belge hatası:** `docs/design/backend.md` sonraki işin karar değerinin içinde olduğunu söyler, kodda değildir. Transaction kararıyla birlikte düzeltilir.
