// SPDX-License-Identifier: LGPL-3.0-only
pragma solidity ^0.8.30;

import {Test} from "forge-std/Test.sol";

import {RewardHub} from "src/RewardHub.sol";
import {StakeHub} from "src/StakeHub.sol";
import {ValidatorSet} from "src/ValidatorSet.sol";

/// @title OIP-56 validator lifecycle checks
/// @notice Exercises the deployed proxies on local forks of ZoneZero.
contract ValidatorLifecycleTest is Test {
    StakeHub private constant HUB = StakeHub(payable(address(0x1002)));
    ValidatorSet private constant COUNCIL = ValidatorSet(address(0x1001));
    address private constant OPERATOR = 0x83dD61E67EBFB60bB4bC3f814D8095CB50217AaA;
    address private constant VALIDATOR = 0x3AeE6025948c380cD0E4e71cBB041337cc0E2C4E;

    function _fork(uint256 height) private {
        vm.createSelectFork("testnet_archive", height);
        assertEq(vm.getChainId(), 612044);
        assertTrue(COUNCIL.isActiveValidator(VALIDATOR));
        _checkStatus(2);
    }

    function _checkStatus(uint8 expected) private view {
        (address[] memory operators, address[] memory validators,, uint8[] memory status,) = HUB.getValidatorDescriptions(0, 1);
        assertEq(operators[0], OPERATOR);
        assertEq(validators[0], VALIDATOR);
        assertEq(status[0], expected);
    }

    function _installOne(uint256 offset) private {
        (address[] memory validators, bytes[] memory keys,,,) = HUB.getValidators(offset, 1);
        vm.txGasPrice(0);
        vm.coinbase(address(this));
        COUNCIL.updateValidators(validators, keys);
    }

    function test_suspend_separateProxyUpgrades() public {
        _fork(44_747_848);
        vm.startPrank(OPERATOR);
        HUB.suspend(2_000_000_000);
        HUB.suspend(0);
        vm.stopPrank();
        assertTrue(HUB.isActiveValidator(OPERATOR));
        assertFalse(COUNCIL.isActiveValidator(VALIDATOR));

        // StakeHub calls the new ValidatorSet interface before that proxy is upgraded.
        _fork(44_747_849);
        vm.expectRevert(bytes(""));
        vm.prank(OPERATOR);
        HUB.suspend(2_000_000_000);
        _checkStatus(2);

        _fork(44_747_899);
        vm.prank(OPERATOR);
        HUB.suspend(2_000_000_000);
        assertFalse(COUNCIL.isActiveValidator(VALIDATOR));
        vm.prank(VALIDATOR);
        HUB.suspendByValidator(0);
        assertTrue(COUNCIL.isActiveValidator(VALIDATOR));
    }

    function test_updateValidators_suspendedMember() public {
        _checkReplacement(46_914_697, true);
        _checkReplacement(46_914_698, false);
        _checkReplacement(48_373_287, false);
    }

    function _checkReplacement(uint256 height, bool retained) private {
        _fork(height);
        uint256 end = vm.getBlockTimestamp() + 100;
        vm.prank(VALIDATOR);
        HUB.suspendByValidator(end);
        _installOne(1);
        assertEq(COUNCIL.isValidator(VALIDATOR), retained);
        vm.warp(end);
        _checkStatus(4);
        (,, uint256[] memory powers,,) = HUB.getValidators(0, 1);
        assertEq(powers[0], 0);
        assertFalse(COUNCIL.isActiveValidator(VALIDATOR));
        vm.warp(end + 1);
        (uint256 stored, bool suspended) = HUB.getValidatorSuspendInfo(OPERATOR);
        assertEq(stored, end);
        assertFalse(suspended);
        (,, powers,,) = HUB.getValidators(0, 1);
        assertEq(powers[0], HUB.getStakedAmount(OPERATOR));
        assertTrue(HUB.isActiveValidator(OPERATOR));
        assertEq(COUNCIL.isActiveValidator(VALIDATOR), retained);
        _checkStatus(retained ? 2 : 1);
    }

    function test_updateValidators_deferAndClearAtDeadline() public {
        _fork(48_373_287);
        uint256 count = COUNCIL.getValidatorCount();
        uint256 end = vm.getBlockTimestamp() + 100;
        vm.prank(OPERATOR);
        HUB.suspend(end);
        assertTrue(HUB.isEligibleValidator(VALIDATOR));
        assertEq(HUB.validatorToActiveOperator(VALIDATOR), address(0));
        vm.expectEmit(address(COUNCIL));
        emit ValidatorSet.ValidatorSetUpdateDeferred();
        _installOne(0);
        assertEq(COUNCIL.getValidatorCount(), count);
        vm.warp(end);
        _checkStatus(4);
        vm.prank(VALIDATOR);
        HUB.suspendByValidator(end);
        (uint256 stored, bool suspended) = HUB.getValidatorSuspendInfo(OPERATOR);
        assertEq(stored, 0);
        assertFalse(suspended);
        _checkStatus(2);
    }

    function test_distributeReward_suspendedProducer() public {
        _fork(48_373_287);
        RewardHub rewards = RewardHub(payable(address(0x1003)));
        vm.roll(vm.getBlockNumber() + 1);
        vm.coinbase(VALIDATOR);
        vm.txGasPrice(0);
        uint256 end = vm.getBlockTimestamp() + 100;
        vm.prank(VALIDATOR);
        HUB.suspendByValidator(end);

        uint256 stake = HUB.getStakedAmount(OPERATOR);
        uint256 reward = rewards.getRewardInfo(0);
        uint256 commission = reward * rewards.commissionRate() / 10_000;
        uint256 tip = 1 ether;
        vm.deal(VALIDATOR, tip);
        vm.expectEmit(address(rewards));
        emit RewardHub.RewardDistributed(VALIDATOR, address(0), reward - commission, 0, 0, 0, commission + tip, true);
        vm.prank(VALIDATOR);
        rewards.distributeReward{value: tip}(VALIDATOR, tip);
        assertEq(HUB.getStakedAmount(OPERATOR), stake);
    }

    function test_unjail_statusPrecedence() public {
        _fork(48_373_287);
        address keeper = HUB.getKeeper();
        uint256 release = vm.getBlockTimestamp() + HUB.offlineJailDuration();
        vm.prank(OPERATOR);
        HUB.suspend(release + 100);
        _checkStatus(4);
        vm.prank(keeper);
        HUB.addToBlackList(OPERATOR);
        _checkStatus(0);
        vm.prank(keeper);
        HUB.removeFromBlackList(OPERATOR);
        vm.warp(release);
        _checkStatus(3);
        assertTrue(HUB.isEligibleValidator(VALIDATOR));
        vm.startPrank(OPERATOR);
        vm.expectRevert(StakeHub.JailedValidator.selector);
        HUB.suspend(0);
        HUB.unjail();
        _checkStatus(4);
        HUB.suspend(0);
        _checkStatus(1);
        assertTrue(COUNCIL.isValidator(VALIDATOR));
        assertFalse(COUNCIL.isActiveValidator(VALIDATOR));
        HUB.revokeValidator();
        vm.stopPrank();
        _checkStatus(0);
        assertFalse(HUB.isValidator(OPERATOR));
        assertTrue(HUB.isEligibleValidator(VALIDATOR));
    }

    function test_unstake_lastCouncilMember() public {
        _fork(48_373_287);
        _installOne(0);
        assertGt(HUB.getActiveValidatorCount(), 1);
        assertFalse(COUNCIL.hasActiveValidators(2));
        address keeper = HUB.getKeeper();
        uint256 stake = HUB.getStakedAmount(OPERATOR);
        vm.expectRevert(StakeHub.NotEnoughValidators.selector);
        vm.prank(keeper);
        HUB.addToBlackList(OPERATOR);
        assertFalse(HUB.isBlackListed(OPERATOR));
        vm.expectRevert(StakeHub.NotEnoughValidators.selector);
        vm.prank(OPERATOR);
        HUB.unstake(stake);
        assertEq(HUB.getStakedAmount(OPERATOR), stake);
        assertTrue(COUNCIL.isActiveValidator(VALIDATOR));
        _checkStatus(2);
    }
}
