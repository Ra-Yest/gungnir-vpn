import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/confirm_sheet.dart';
import 'package:gungnir_vpn/ui/screens/subscription/subscription_manager.dart';

void main() {
  testWidgets('adds, switches and deletes subscriptions',
      (WidgetTester tester) async {
    tester.view.physicalSize = const Size(800, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final SimEngineClient sim = SimEngineClient();
    addTearDown(sim.dispose);
    await tester.pumpWidget(ProviderScope(
        overrides: [engineClientProvider.overrideWithValue(sim)],
        child: MaterialApp(
            theme: AppTheme.dark(),
            locale: const Locale('ru'),
            supportedLocales: AppLocalizations.supportedLocales,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            home: const Scaffold(body: SubscriptionManager()))));
    final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byType(SubscriptionManager)));
    container
        .read(subscriptionProvider.notifier)
        .applySnapshot(await sim.getSnapshot());
    await tester.pumpAndSettle();
    final String first =
        container.read(subscriptionProvider).activeSubscriptionId;
    await tester.tap(find.byKey(SubscriptionManager.addKey));
    await tester.pumpAndSettle();
    await tester.enterText(
        find.byKey(const ValueKey<String>('subscription-url-input')),
        'https://example.invalid/sub-two');
    await tester
        .tap(find.byKey(const ValueKey<String>('subscription-url-submit')));
    await tester.pumpAndSettle();
    expect(container.read(subscriptionProvider).subscriptions.length, 2);
    final String second =
        container.read(subscriptionProvider).activeSubscriptionId;
    expect(second, isNot(first));
    await tester.tap(find.byKey(ValueKey<String>('subscription-row-$first')));
    await tester.pumpAndSettle();
    expect(container.read(subscriptionProvider).activeSubscriptionId, first);
    await tester
        .tap(find.byKey(ValueKey<String>('subscription-delete-$second')));
    await tester.pumpAndSettle();
    await tester.tap(find.descendant(
        of: find.byType(ConfirmSheet), matching: find.byType(FilledButton)));
    await tester.pumpAndSettle();
    expect(container.read(subscriptionProvider).subscriptions.length, 1);
    expect(container.read(subscriptionProvider).activeSubscriptionId, first);
  });
}
