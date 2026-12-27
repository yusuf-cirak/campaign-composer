# 10: Mesajları limite uyarak gönderme

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Gönderim zinciri); D14, D15, D17, D19, D20, D42, D54, D55, D59, D62

## Ne yapılacak

Hazırlanan gönderimler mock provider'a gider ve provider hepsini kabul eder. Her istek tek kampanyaya aittir. Kaç worker çalışırsa çalışsın kanal başına saniyede 100 mesaj aşılmaz.

## Önce bitmesi gerekenler

- [08: Gerçekçi mock provider](08-mock-provider.md)
- [09: Kampanyayı başlatma ve alıcıları hazırlama](09-baslatma-ve-hazirlama.md)

## Dikkat

- Sıra alma ölçümü D20'dedir: geç kalan worker sırasını bırakmazsa limit iki katına çıkar.
- River'ın zincir, çökme ve kilit davranışı denendi: [ADR 0028](../adr/0028-kilit-sirasi.md) ve `research/backend-libraries` branch'i. Denemeler burada kalıcı teste dönüşür.
- Bu ticket hatasız provider'ı kapsar ve gönderimleri `provider_sent` durumuna getirir. Teslim sonucu ve kampanyanın tamamlanması 19'da, hatalar 12 ve 13'tedir.

## Kabul kriterleri

- [x] Kanal kilidi, tekil anahtar, `batch_id` koşulu ve saniyede 100 limiti birer kez kaldırılınca bir test düşer; testlerin adı buraya yazılır (D62)
  - Kanal kilidi: `TestSend_CancelBeforeTheLastCheckSendsNothing`. Tekil anahtar: `TestSend_SecondDeliveryForAPersonIsImpossible`. `batch_id`: `TestSend_FrozenRunWritesOnlyItsOwnBatch`. Limit: `TestSend_FiveThousandPeopleAndFiveWorkers`, `TestSend_BigCampaignsTakeTurns`. Her koruma tek tek kaldırılıp denendi (2026-12-27)
- [x] Ortak son kontrol gönderim yapan her testin sonunda çalışır (spec §12)
  - `checkSending`, `newStack` ile açılan her testin sonunda kendiliğinden çalışır
- [x] İsmi `<a href=…>` veya `{{last_name}}` olan müşteriye giden email'de isim düz metin görünür
  - `TestSend_NamesArePlainText`
- [x] İstek ortak örnek dosyasına uyar (D59)
  - `TestSend_RequestMatchesTheSharedExamples`
- [x] Bağlantı istek ortasında koparsa veya provider 307 dönerse HTTP istemcisi isteği kendiliğinden tekrar yollamaz
  - `TestSend_ClientNeverRepeatsARequest`
- [x] 5.000 email'lik kampanyada provider tam 5.000 farklı mesaj alır ve bütün gönderimler `provider_sent` olur
  - `TestSend_FiveThousandPeopleAndFiveWorkers`
- [x] Bir istekte yalnızca tek kampanyanın tek kanalının kişileri bulunur
  - `TestSend_FiveThousandPeopleAndFiveWorkers`
- [x] 5 worker ile herhangi bir 1 saniyede kanal başına en fazla 100 mesaj gönderilir
  - `TestSend_FiveThousandPeopleAndFiveWorkers`
- [x] Sırasına geç kalan worker'ın göndermediği testle gösterilir
  - `TestSend_LateWorkerGivesItsTurnUp`
- [x] 3 worker açıkken bir kanalda aynı anda tek gönderim işi çalışır
  - `TestSend_FiveThousandPeopleAndFiveWorkers` (5 worker)
- [x] Yerine başka iş başlamış, sonradan uyanan iş yalnızca hâlâ `sending` ve aynı `batch_id`'yi taşıyan satırları yazar; sayaç iki kez artmaz
  - `TestSend_FrozenRunWritesOnlyItsOwnBatch`
- [x] Donup uyanan iş, yerine başlayan işin zincirini bitirmez ve ikinci bir zincir açmaz
  - `TestSend_FrozenRunWritesOnlyItsOwnBatch`
- [x] Periyodik iş kapalıyken, zincir tam biterken eklenen kişi yine gönderilir; iki yarış sırası da testte zorlanır
  - `TestSend_PersonAddedBeforeTheChainLooks`, `TestSend_PersonAddedAfterTheChainLooked`
- [x] Sonraki tur 15 dakika sonraya kuruluyken hazırlanan kampanya hemen gönderilmeye başlar
  - `TestSend_NewCampaignDoesNotWaitForALaterRetry`
- [x] Zincir tam biterken başlatılan kampanya en geç 10 saniyede gönderilmeye başlar
  - `TestSend_LaunchAtTheEndOfAChainStartsAtOnce`
- [x] SMS kanalı beklemedeyken email devam eder
  - `TestSend_PausedSMSDoesNotStopEmail`
- [x] 1 milyon satırda bir batch'in bütün veritabanı süresi ölçülür (kampanya seçimi ve izin sorgusu dahil) ve [ADR 0008](../adr/0008-kanal-basina-tek-zincir.md) dosyasına yazılır
  - 26 ms (ortanca), 37 ms (en uzun): [ADR 0008](../adr/0008-kanal-basina-tek-zincir.md)
- [x] 5.000 kişilik kampanya sürerken başlatılan 50 kişilik kampanyanın mesajları 10 saniyede provider'a gider
  - `TestSend_FiveThousandPeopleAndFiveWorkers`: 1,1 saniye
- [x] İki büyük kampanya turları sırayla alır
  - `TestSend_BigCampaignsTakeTurns`
- [x] Sayaçların toplamı her an gönderim satırı sayısına eşittir
  - `TestSend_FiveThousandPeopleAndFiveWorkers` gönderim boyunca karşılaştırır
- [x] Son kontrol, sayımla aynı kural SQL'ini kullanır; veri değişmediyse sayılan herkes son kontrolden geçer
  - `TestSend_LaunchedCampaignReachesEverybodyCounted`, `TestSend_LastCheckSkipsWhoeverChanged`; ikisi de `segment` fonksiyonunu çağırır
- [x] İsmi boş müşteriye "Değerli Müşterimiz" yazılır; işlenmemiş değişken içeren mesaj gitmez
  - `TestSend_NamesArePlainText`, `TestSend_UnresolvedVariableNeverLeaves`
- [x] İşlenmemiş değişken içeren mesajın nedeni `unresolved_variable` olur
  - `TestSend_UnresolvedVariableNeverLeaves`

## Comments

- Valkey kabul kaydı 13'te eklenir, çünkü onu okuyan kurtarma adımı oradadır.
- Donup uyanan iş, yerine başlayan iş bitene kadar dönmez (`AwaitReplacement`). River bitişi iş satırına yazar ve deneme numarasına bakmaz; hemen dönseydi diğer işi bitmiş sayardı.
