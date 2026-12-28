# 37: Süreç ölümleri ve ölüm anı

Status: ready-for-agent

**Kaynak:** D63, D64, D65; spec §14 (`worker`'ın ölüm anı); [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

Koşu `worker`, `api`, Valkey ve Postgres'i gerçekten öldürür. `worker` seçilen anda, işi yaparken ölür.

## Önce bitmesi gerekenler

- [32](32-docker-kapisi.md)
- [33](33-provider-ariza-plani.md)
- [35](35-sozlerin-denetimi.md)

## Dikkat

- Uygulama koduna dal girmez; `worker` dışarıdan bekletilir.
- 1. an için iş, kilitten sonra başlamış olmalıdır; yoksa önceki turun kaydı vurulabilir.
- Provider bekletmesi istemcinin 10 saniyesinden kısadır; yetişilemezse sonuç "denenmedi"dir.

## Kabul kriterleri

- [ ] Dört an ve "iptal sürerken" ayrı ayrı yakalanır, spec'teki izleriyle kanıtlanır
- [ ] 1. anda provider'a sorulmadan yeniden gönderilir; 2. anda sorulur, bulunamaz, gönderilir; 3. anda bulunur, gönderilmez; 4. anda Valkey'den anlaşılır
- [ ] Anı kaçıran koşu "denenmedi" olur ve nedenini yazar
- [ ] `worker` ölümü: iki kanal da en geç 2,5 dakikada sürer, yarım batch kaybolmaz ve yinelenmez
- [ ] 2 `worker` seçilince ikincisi River lideridir; liderin öldüğü kanıtta yazar
- [ ] `api` ölümü: gönderim durmaz, kaçan webhook'ların sonucu bulunur
- [ ] Valkey ölümü: gönderim durmaz
- [ ] Postgres ölümü: dönünce en geç 2,5 dakikada gönderim sürer; `runner` o sırada koşuyu sürdürür
- [ ] İptal: yoldaki istek dışında yeni mesaj gitmez, bekleyenler `skipped` olur
- [ ] "Yapılacak" yazılıp ölen `runner`, süreç ölümünü ikinci kez vermez; Docker'daki son ölüm saatine bakar
- [ ] Docker'a erişim yoksa süreç ölümü seçilemez, neden bildirilir
